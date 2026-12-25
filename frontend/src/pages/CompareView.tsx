import { useNavigate } from 'react-router-dom'
export default function CompareView() {
  const nav = useNavigate()
  return <div className="p-6"><button onClick={()=>nav('/')} className="text-blue-600">← Back</button><p>Use universe comparison tab.</p></div>
}
