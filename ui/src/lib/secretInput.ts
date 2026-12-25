/** Asks the common password managers (1Password, LastPass, Bitwarden, Dashlane) to leave a field alone. */
export const NO_FILL = {
  autoComplete: 'off',
  'data-1p-ignore': 'true',
  'data-lpignore': 'true',
  'data-bwignore': 'true',
  'data-form-type': 'other',
} as const

/**
 * Browsers fill the site's sign-in into any form that has a password field,
 * whatever autocomplete says: the user name into the text field before it too.
 * So a secret that is not the user's own password is a text field masked by
 * CSS. A browser that cannot mask keeps the password field.
 */
export function secretInputProps(canMask: boolean) {
  return canMask
    ? { ...NO_FILL, type: 'text', spellCheck: false, autoCapitalize: 'off', autoCorrect: 'off', style: { WebkitTextSecurity: 'disc' } }
    : { ...NO_FILL, type: 'password', autoComplete: 'new-password' }
}

export const canMaskText = () => typeof CSS !== 'undefined' && CSS.supports('-webkit-text-security', 'disc')
