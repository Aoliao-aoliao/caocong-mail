// Shared theme state for the marketing site. Uses the same localStorage key
// ("theme") as the mail app at /app/ so the two SPAs stay in sync on the same
// domain. The inline script in index.html applies the .dark class before paint
// to avoid a flash; this module just provides reactivity for components.
import { ref } from 'vue'

const isDark = ref(
  typeof document !== 'undefined' &&
  document.documentElement.classList.contains('dark')
)

function apply(next) {
  isDark.value = next
  document.documentElement.classList.toggle('dark', next)
  try {
    localStorage.setItem('theme', next ? 'dark' : 'light')
  } catch {}
}

export function toggleTheme() {
  apply(!isDark.value)
}

export function useTheme() {
  return { isDark, toggleTheme }
}
