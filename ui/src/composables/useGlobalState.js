import { reactive } from 'vue'
import { Message } from '@arco-design/web-vue'

export const globalState = reactive({
    snackbar: { show: false, text: '', color: 'success' },
    wsStatus: { connected: false },
    navTitle: ''
})

export const showMessage = (text, color = 'success') => {
    const typeMap = {
        'success': 'success',
        'error': 'error',
        'warning': 'warning',
        'info': 'info'
    }
    const type = typeMap[color] || 'info'
    
    Message[type]({
        content: text,
        duration: 3000
    })
}
