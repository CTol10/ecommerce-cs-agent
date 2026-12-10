import ChatPage from './ChatPage'
import ConsolePage from './ConsolePage'
import './App.css'

function App() {
  const isConsole = window.location.pathname.startsWith('/console')
  return isConsole ? <ConsolePage /> : <ChatPage />
}

export default App
