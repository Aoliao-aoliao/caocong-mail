package imap

import (
	"context"
	"errors"
	"hash/fnv"
	"io"
	"strings"
	"time"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/backend"
	"github.com/emersion/go-imap/backend/backendutil"
	"github.com/emersion/go-imap/server"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nodemail/backend/internal/clientproto"
)

type Backend struct {
	db *pgxpool.Pool
}

func (b *Backend) Login(connInfo *imap.ConnInfo, username, password string) (backend.User, error) {
	remoteAddr := ""
	if connInfo != nil && connInfo.RemoteAddr != nil {
		remoteAddr = connInfo.RemoteAddr.String()
	}
	if clientproto.IsAuthBlocked("imap", remoteAddr, username) {
		return nil, backend.ErrInvalidCredentials
	}
	auth, err := clientproto.AuthenticateMailbox(context.Background(), b.db, username, password)
	if err != nil {
		clientproto.RecordAuthFailure("imap", remoteAddr, username)
		return nil, backend.ErrInvalidCredentials
	}
	clientproto.RecordAuthSuccess("imap", remoteAddr, username)
	return &User{
		db:        b.db,
		auth:      auth,
		rateLimit: clientproto.LoadProtocolRateLimit(context.Background(), b.db, "imap_rate_limit_per_minute", 200),
	}, nil
}

type User struct {
	db        *pgxpool.Pool
	auth      *clientproto.MailboxAuth
	rateLimit int
}

var errIMAPRateLimited = errors.New("IMAP command rate limit exceeded")

const maxIMAPAppendSize = 50 * 1024 * 1024

func (u *User) allowCommand() error {
	if !clientproto.AllowProtocolCommand("imap", u.auth.UserID, u.rateLimit) {
		return errIMAPRateLimited
	}
	return nil
}

func (u *User) Username() string { return u.auth.Address }

func (u *User) ListMailboxes(subscribed bool) ([]backend.Mailbox, error) {
	if err := u.allowCommand(); err != nil {
		return nil, err
	}
	names, err := clientproto.ListFolderNames(context.Background(), u.db, u.auth.MailboxID)
	if err != nil {
		return nil, err
	}
	mailboxes := make([]backend.Mailbox, 0, len(names))
	for _, name := range names {
		mailboxes = append(mailboxes, &Mailbox{db: u.db, auth: u.auth, name: name, rateLimit: u.rateLimit})
	}
	return mailboxes, nil
}

func (u *User) GetMailbox(name string) (backend.Mailbox, error) {
	names, err := clientproto.ListFolderNames(context.Background(), u.db, u.auth.MailboxID)
	if err != nil {
		return nil, err
	}
	for _, item := range names {
		if strings.EqualFold(item, name) {
			return &Mailbox{db: u.db, auth: u.auth, name: item, rateLimit: u.rateLimit}, nil
		}
	}
	return nil, backend.ErrNoSuchMailbox
}

func (u *User) CreateMailbox(name string) error {
	if err := u.allowCommand(); err != nil {
		return err
	}
	return clientproto.CreateFolder(context.Background(), u.db, u.auth.MailboxID, name)
}

func (u *User) DeleteMailbox(name string) error {
	if err := u.allowCommand(); err != nil {
		return err
	}
	return clientproto.DeleteFolder(context.Background(), u.db, u.auth.MailboxID, name)
}

func (u *User) RenameMailbox(existingName, newName string) error {
	if err := u.allowCommand(); err != nil {
		return err
	}
	return clientproto.RenameFolder(context.Background(), u.db, u.auth.MailboxID, existingName, newName)
}

func (u *User) Logout() error { return nil }

type Mailbox struct {
	db        *pgxpool.Pool
	auth      *clientproto.MailboxAuth
	name      string
	rateLimit int
}

func (m *Mailbox) allowCommand() error {
	if !clientproto.AllowProtocolCommand("imap", m.auth.UserID, m.rateLimit) {
		return errIMAPRateLimited
	}
	return nil
}

func (m *Mailbox) Name() string { return m.name }

func (m *Mailbox) Info() (*imap.MailboxInfo, error) {
	return &imap.MailboxInfo{Name: m.name, Delimiter: "/"}, nil
}

func (m *Mailbox) Status(items []imap.StatusItem) (*imap.MailboxStatus, error) {
	if err := m.allowCommand(); err != nil {
		return nil, err
	}
	msgs, err := clientproto.ListMessageHeaders(context.Background(), m.db, m.auth.MailboxID, m.name)
	if err != nil {
		return nil, err
	}
	status := imap.NewMailboxStatus(m.name, items)
	status.Flags = []string{imap.SeenFlag, imap.FlaggedFlag, imap.DeletedFlag, imap.DraftFlag}
	status.PermanentFlags = []string{imap.SeenFlag, imap.FlaggedFlag, imap.DeletedFlag, imap.DraftFlag, "\\*"}
	status.UidValidity = mailboxUidValidity(m.auth.MailboxID, m.name)
	status.UidNext = highestUID(msgs) + 1
	status.Messages = uint32(len(msgs))
	status.UnseenSeqNum = unseenSeqNum(msgs)
	for _, item := range items {
		switch item {
		case imap.StatusMessages:
			status.Messages = uint32(len(msgs))
		case imap.StatusUidNext:
			status.UidNext = highestUID(msgs) + 1
		case imap.StatusUidValidity:
			status.UidValidity = mailboxUidValidity(m.auth.MailboxID, m.name)
		case imap.StatusRecent:
			status.Recent = 0
		case imap.StatusUnseen:
			status.Unseen = unseenCount(msgs)
		}
	}
	return status, nil
}

func (m *Mailbox) SetSubscribed(subscribed bool) error { return m.allowCommand() }
func (m *Mailbox) Check() error                        { return m.allowCommand() }

func (m *Mailbox) ListMessages(uid bool, seqset *imap.SeqSet, items []imap.FetchItem, ch chan<- *imap.Message) error {
	defer close(ch)
	if err := m.allowCommand(); err != nil {
		return err
	}
	ctx := context.Background()

	// Phase 1: always use header-only query to build seqnum↔uid mapping.
	// This loads NO body_text/body_html — just metadata rows.
	headers, err := clientproto.ListMessageHeaders(ctx, m.db, m.auth.MailboxID, m.name)
	if err != nil {
		return err
	}

	// Phase 2: if body sections are needed, collect only the matching IDs and
	// load their full content in a single targeted query.
	var fullMsgMap map[string]*clientproto.MailMessage
	if needsRawBody(items) {
		var matchIDs []string
		for i, hdr := range headers {
			seqNum := uint32(i + 1)
			currentID := seqNum
			if uid {
				currentID = clientproto.SyntheticUIDFromItem(&hdr)
			}
			if seqset.Contains(currentID) {
				matchIDs = append(matchIDs, hdr.ID)
			}
		}
		if len(matchIDs) > 0 {
			fullMsgs, ferr := clientproto.GetFullMessagesByIDs(ctx, m.db, matchIDs)
			if ferr == nil {
				fullMsgMap = make(map[string]*clientproto.MailMessage, len(fullMsgs))
				for i := range fullMsgs {
					fullMsgMap[fullMsgs[i].ID] = &fullMsgs[i]
				}
			}
		}
	}

	for i := range headers {
		hdr := &headers[i]
		seqNum := uint32(i + 1)
		currentID := seqNum
		if uid {
			currentID = clientproto.SyntheticUIDFromItem(hdr)
		}
		if !seqset.Contains(currentID) {
			continue
		}
		// Use full message data when available, otherwise header-only is enough.
		msgToFetch := hdr
		if fullMsgMap != nil {
			if full, ok := fullMsgMap[hdr.ID]; ok {
				msgToFetch = full
			}
		}
		fetched, err := fetchMessage(ctx, m.db, seqNum, msgToFetch, items)
		if err != nil {
			continue
		}
		ch <- fetched
	}
	return nil
}

func (m *Mailbox) SearchMessages(uid bool, criteria *imap.SearchCriteria) ([]uint32, error) {
	if err := m.allowCommand(); err != nil {
		return nil, err
	}
	msgs, err := clientproto.ListMessageHeaders(context.Background(), m.db, m.auth.MailboxID, m.name)
	if err != nil {
		return nil, err
	}
	needsRaw := searchNeedsRaw(criteria)
	var ids []uint32
	for i, item := range msgs {
		var raw []byte
		if needsRaw {
			// Only load full body when criteria requires body/text/header search.
			// For simple UID/flags/date searches this is skipped entirely.
			fullItem, ferr := clientproto.GetMessageByID(context.Background(), m.db, item.ID)
			if ferr != nil {
				continue
			}
			raw, _ = clientproto.BuildRawMessageWithStore(context.Background(), m.db, fullItem, "./uploads")
		}
		ok, err := matchMessage(uint32(i+1), clientproto.SyntheticUIDFromItem(&item), raw, &item, criteria)
		if err != nil || !ok {
			continue
		}
		if uid {
			ids = append(ids, clientproto.SyntheticUIDFromItem(&item))
		} else {
			ids = append(ids, uint32(i+1))
		}
	}
	return ids, nil
}

func (m *Mailbox) CreateMessage(flags []string, date time.Time, body imap.Literal) error {
	if err := m.allowCommand(); err != nil {
		return err
	}
	if body == nil || body.Len() < 0 || body.Len() > maxIMAPAppendSize {
		return errors.New("IMAP APPEND message exceeds the 50 MB limit")
	}
	raw, err := io.ReadAll(io.LimitReader(body, maxIMAPAppendSize+1))
	if err != nil {
		return err
	}
	if len(raw) > maxIMAPAppendSize {
		return errors.New("IMAP APPEND message exceeds the 50 MB limit")
	}
	isDraft := false
	for _, f := range flags {
		if f == imap.DraftFlag {
			isDraft = true
			break
		}
	}
	return clientproto.AppendMessage(context.Background(), m.db, m.auth.MailboxID, m.name, raw, isDraft)
}

func (m *Mailbox) UpdateMessagesFlags(uidMode bool, seqset *imap.SeqSet, operation imap.FlagsOp, flags []string) error {
	if err := m.allowCommand(); err != nil {
		return err
	}
	msgs, err := clientproto.ListMessageHeaders(context.Background(), m.db, m.auth.MailboxID, m.name)
	if err != nil {
		return err
	}

	var ids []string
	for i, item := range msgs {
		currentID := uint32(i + 1)
		if uidMode {
			currentID = clientproto.SyntheticUIDFromItem(&item)
		}
		if seqset.Contains(currentID) {
			ids = append(ids, item.ID)
		}
	}

	var (
		isRead    *bool
		isStarred *bool
		isDeleted *bool
	)
	for _, flag := range flags {
		switch flag {
		case imap.SeenFlag:
			value := operation != imap.RemoveFlags
			isRead = &value
		case imap.FlaggedFlag:
			value := operation != imap.RemoveFlags
			isStarred = &value
		case imap.DeletedFlag:
			value := operation != imap.RemoveFlags
			isDeleted = &value
		}
	}
	return clientproto.UpdateFlags(context.Background(), m.db, ids, isRead, isStarred, isDeleted)
}

func (m *Mailbox) CopyMessages(uidMode bool, seqset *imap.SeqSet, dest string) error {
	if err := m.allowCommand(); err != nil {
		return err
	}
	msgs, err := clientproto.ListMessageHeaders(context.Background(), m.db, m.auth.MailboxID, m.name)
	if err != nil {
		return err
	}
	var ids []string
	for i, item := range msgs {
		currentID := uint32(i + 1)
		if uidMode {
			currentID = clientproto.SyntheticUIDFromItem(&item)
		}
		if seqset.Contains(currentID) {
			ids = append(ids, item.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return clientproto.CopyMessages(context.Background(), m.db, m.auth.MailboxID, ids, dest)
}

func (m *Mailbox) Expunge() error {
	if err := m.allowCommand(); err != nil {
		return err
	}
	msgs, err := clientproto.ListMessageHeaders(context.Background(), m.db, m.auth.MailboxID, m.name)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(msgs))
	for _, item := range msgs {
		if item.IsDeleted {
			ids = append(ids, item.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return clientproto.DeleteMessages(context.Background(), m.db, ids)
}

func fetchMessage(ctx context.Context, db *pgxpool.Pool, seqNum uint32, item *clientproto.MailMessage, clientItems []imap.FetchItem) (*imap.Message, error) {
	var raw []byte
	rawComplete := true
	if needsRawBody(clientItems) {
		needAll, neededAtt := analyzeBodyNeeds(clientItems)
		// Only read attachment bytes the client actually requested. iPhone Mail
		// typically fetches the text/html body part first and downloads
		// attachments on demand, so this avoids pulling large attachments from
		// storage just to render the body.
		included := 0
		includeAttachment := func(index int) bool {
			// Attachment i sits at top-level MIME part index (2+i) in the
			// multipart/mixed message (part 1 is the text/alternative body).
			ok := needAll || neededAtt[2+index]
			if ok {
				included++
			}
			return ok
		}
		var err error
		raw, err = clientproto.BuildRawMessagePartial(ctx, db, item, "./uploads", includeAttachment)
		if err != nil {
			return nil, err
		}
		rawComplete = needAll || included == len(item.Attachments)
	}
	size := uint32(item.SizeBytes)
	// Only trust len(raw) as the message size when the full message (all
	// attachments) was built; a partial build would under-report RFC822.SIZE.
	if len(raw) > 0 && rawComplete {
		size = uint32(len(raw))
	}
	flags := messageFlags(item)
	msg := &memoryMessage{
		uid:     clientproto.SyntheticUIDFromItem(item),
		date:    item.ReceivedAt,
		size:    size,
		flags:   flags,
		body:    raw,
		mailMsg: item,
	}
	// Merge base items with client items, deduplicating to avoid repeated fields
	// (e.g. UID appearing twice when client sends UID FETCH).
	// Do NOT add RFC822.SIZE to baseItems — only report it when client explicitly
	// asks, at which point raw is already built and size is accurate.
	seen := map[imap.FetchItem]bool{}
	baseItems := []imap.FetchItem{imap.FetchFlags, imap.FetchInternalDate, imap.FetchUid}
	allItems := make([]imap.FetchItem, 0, len(baseItems)+len(clientItems))
	for _, it := range append(baseItems, clientItems...) {
		if !seen[it] {
			seen[it] = true
			allItems = append(allItems, it)
		}
	}
	// When serving any BODY section, also include BODYSTRUCTURE in the response.
	// This lets clients with stale cached BODYSTRUCTURE (e.g. iPhone Mail) update
	// their local copy without needing to re-run a separate BODYSTRUCTURE fetch.
	if msg.mailMsg != nil && needsRawBody(clientItems) {
		if !seen[imap.FetchBodyStructure] {
			seen[imap.FetchBodyStructure] = true
			allItems = append(allItems, imap.FetchBodyStructure)
		}
	}
	return msg.Fetch(seqNum, allItems), nil
}

// needsRawBody returns true when clientItems contains a BODY[...] section
// request that requires the full raw message to be built.
func needsRawBody(items []imap.FetchItem) bool {
	for _, item := range items {
		switch item {
		case imap.FetchBody, imap.FetchBodyStructure, imap.FetchEnvelope,
			imap.FetchFlags, imap.FetchInternalDate, imap.FetchRFC822Size, imap.FetchUid:
			// handled without raw body
		default:
			if sec, err := imap.ParseBodySectionName(item); err == nil {
				// Only need raw bytes for entire message or text/part sections.
				// BODY[HEADER] and BODY[HEADER.FIELDS ...] need raw but only header.
				// For now return true for any BODY[] section to keep behavior correct.
				_ = sec
				return true
			}
		}
	}
	return false
}

// analyzeBodyNeeds inspects the requested FETCH items and reports which
// attachment bytes are actually needed to satisfy them.
//   - needAll is true when a whole-message section is requested (BODY[],
//     RFC822, BODY[TEXT], RFC822.TEXT), which includes all attachments.
//   - neededAtt holds the top-level MIME part indexes of specifically
//     requested attachment parts (e.g. BODY[2] -> neededAtt[2]).
//
// Requests for header-only sections or the text/html body subtree (path
// starting at part 1) need no attachment bytes at all.
func analyzeBodyNeeds(items []imap.FetchItem) (needAll bool, neededAtt map[int]bool) {
	neededAtt = map[int]bool{}
	for _, item := range items {
		switch item {
		case imap.FetchBody, imap.FetchBodyStructure, imap.FetchEnvelope,
			imap.FetchFlags, imap.FetchInternalDate, imap.FetchRFC822Size, imap.FetchUid:
			continue
		}
		sec, err := imap.ParseBodySectionName(item)
		if err != nil {
			continue
		}
		if len(sec.Path) == 0 {
			// Whole-message body (BODY[]/RFC822) or its text (BODY[TEXT])
			// includes the attachments; HEADER/MIME specifiers do not.
			if sec.Specifier == imap.EntireSpecifier || sec.Specifier == imap.TextSpecifier {
				needAll = true
			}
			continue
		}
		// Part path: index 1 is the text/alternative body subtree (no
		// attachments); index >= 2 addresses an attachment part.
		if top := sec.Path[0]; top >= 2 {
			neededAtt[top] = true
		}
	}
	return needAll, neededAtt
}

// searchNeedsRaw returns true only when the search criteria requires parsing
// the raw message bytes (body text search, header field search, etc.).
// For simple UID/flags/date searches, raw bytes are not needed.
func searchNeedsRaw(criteria *imap.SearchCriteria) bool {
	if len(criteria.Body) > 0 || len(criteria.Text) > 0 || len(criteria.Header) > 0 {
		return true
	}
	for _, sub := range criteria.Not {
		if searchNeedsRaw(sub) {
			return true
		}
	}
	for _, pair := range criteria.Or {
		if searchNeedsRaw(pair[0]) || searchNeedsRaw(pair[1]) {
			return true
		}
	}
	return false
}

func matchMessage(seqNum, uid uint32, raw []byte, item *clientproto.MailMessage, criteria *imap.SearchCriteria) (bool, error) {
	size := uint32(len(raw))
	if size == 0 {
		size = uint32(item.SizeBytes)
	}
	msg := &memoryMessage{
		uid:   uid,
		date:  item.ReceivedAt,
		size:  size,
		flags: messageFlags(item),
		body:  raw,
	}
	return msg.Match(seqNum, criteria)
}

func messageFlags(item *clientproto.MailMessage) []string {
	flags := []string{}
	if item.IsRead {
		flags = append(flags, imap.SeenFlag)
	}
	if item.IsStarred {
		flags = append(flags, imap.FlaggedFlag)
	}
	if item.IsDeleted {
		flags = append(flags, imap.DeletedFlag)
	}
	if item.IsDraft {
		flags = append(flags, imap.DraftFlag)
	}
	return flags
}

func highestUID(items []clientproto.MailMessage) uint32 {
	var max uint32
	for _, item := range items {
		if uid := clientproto.SyntheticUIDFromItem(&item); uid > max {
			max = uid
		}
	}
	if max == 0 {
		max = 1
	}
	return max
}

func unseenSeqNum(items []clientproto.MailMessage) uint32 {
	for i, item := range items {
		if !item.IsRead {
			return uint32(i + 1)
		}
	}
	return 0
}

func unseenCount(items []clientproto.MailMessage) uint32 {
	var count uint32
	for _, item := range items {
		if !item.IsRead {
			count++
		}
	}
	return count
}

func mailboxUidValidity(mailboxID, name string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(mailboxID))
	_, _ = h.Write([]byte("/"))
	_, _ = h.Write([]byte(name))
	v := h.Sum32()
	if v == 0 {
		v = 1
	}
	return v
}

var _ backend.Backend = (*Backend)(nil)
var _ backend.User = (*User)(nil)
var _ backend.Mailbox = (*Mailbox)(nil)
var _ server.ConnExtension = nil
var _ = backendutil.UpdateFlags
