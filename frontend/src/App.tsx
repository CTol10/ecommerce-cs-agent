import ChatPage from './ChatPage'
import ConsolePage from './ConsolePage'
import './App.css'

function App() {
  const path = window.location.pathname
  const isConsole = path === '/console' || path.startsWith('/console/')
  return isConsole ? <ConsolePage /> : <ChatPage />
}

export default App
