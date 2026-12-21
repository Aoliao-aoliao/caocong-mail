export function resolveOnboardingStartStep({
  hasInitialPassword,
  canUsePasswordRecovery,
  hasVerifiedRecoveryEmail,
}) {
  if (hasInitialPassword) return 0
  if (!canUsePasswordRecovery || hasVerifiedRecoveryEmail) return 2
  return 1
}

export function resolveStepAfterPassword({
  canUsePasswordRecovery,
  hasVerifiedRecoveryEmail,
}) {
  return !canUsePasswordRecovery || hasVerifiedRecoveryEmail ? 2 : 1
}
