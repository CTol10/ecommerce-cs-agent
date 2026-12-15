import ChatPage from './ChatPage'
import ConsolePage from './ConsolePage'
import './App.css'

function App() {
  const path = window.location.pathname
  const isConsole = path === '/console' || path.startsWith('/console/')
  if (isConsole) return <ConsolePage />

  // 手写路由：/chat/:conversationId 按会话恢复，其余路径交给聊天页按「最近会话」定位。
  const chatMatch = /^\/chat\/(\d+)$/.exec(path)
  return <ChatPage initialConversationId={chatMatch ? Number(chatMatch[1]) : null} />
}

export default App
