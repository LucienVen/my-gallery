import { ref } from 'vue'

// 只有明确点确认才执行，Esc 与取消均保留原状。
export const prompt = ref<{ title: string; message: string; finish: (ok: boolean) => void }>()
export function ask(title: string, message: string) {
  return new Promise<boolean>((resolve) => {
    prompt.value = {
      title,
      message,
      finish(ok) {
        prompt.value = undefined
        resolve(ok)
      },
    }
  })
}
