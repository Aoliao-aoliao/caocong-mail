import fs from 'node:fs'
import path from 'node:path'

const root = path.resolve(import.meta.dirname, '..', '..')
const read = (name) => fs.readFileSync(path.join(root, name), 'utf8')
const backend = read('backend/internal/api/v1/org_admin.go')
const handlers = read('backend/internal/api/v1/handlers.go')
const page = read('frontend/src/views/OrganizationsView.vue')
const plans = read('frontend/src/views/admin/PlansView.vue')
const checkout = read('frontend/src/views/CheckoutView.vue')
const personalPlans = read('frontend/src/views/PlanView.vue')
const adminUsers = read('frontend/src/views/admin/UsersView.vue')
const migration = read('backend/db/migrations/065_organization_send_daily_reservations.sql')

const checks = [
  [backend, 'json:"send_usage"', 'organization subscription API send_usage field'],
  [backend, 'OrganizationSentToday', 'organization subscription API usage lookup'],
  [page, 'subscription.send_usage.sent_today', 'organization page current usage'],
  [page, 'subscription.send_usage?.active', 'organization page active-plan guard'],
  [page, 'currentSendLimit(subscription)', 'organization page effective send limit'],
  [plans, "'0=组织不限量'", 'business zero-limit explanation'],
  [plans, "'0=不提高账号基础额度'", 'personal zero-limit explanation'],
  [checkout, 'sendQuotaUnlimited', 'business checkout unlimited label'],
  [checkout, 'sendQuotaInherited', 'personal checkout inherited label'],
  [personalPlans, 'sendQuotaInherited', 'personal plan-card inherited label'],
  [migration, 'PRIMARY KEY (organization_id, usage_day)', 'organization/day atomic ledger'],
  [handlers, '"recipients_sent_today"', 'admin personal recipient usage API'],
  [adminUsers, 'userStats.value?.recipients_sent_today', 'admin personal recipient usage page'],
]

const missing = checks.filter(([source, needle]) => !source.includes(needle))
if (missing.length) {
  for (const [, , label] of missing) console.error(`Missing organization send-quota contract: ${label}`)
  process.exit(1)
}

console.log(`Organization send-quota contract OK — ${checks.length} API/page invariants checked.`)
