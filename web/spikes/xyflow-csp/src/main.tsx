import '@xyflow/react/dist/style.css'
import './index.css'

import {
  Background,
  Controls,
  type Edge,
  Handle,
  MiniMap,
  type Node,
  type NodeProps,
  Position,
  ReactFlow,
  addEdge,
  useEdgesState,
  useNodesState,
} from '@xyflow/react'
import { StrictMode, useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'

// Every violation the page meets, for the spike's reader and for a script to read (window.cspViolations).
const violations: string[] = []
document.addEventListener('securitypolicyviolation', (e) => violations.push(`${e.effectiveDirective}: ${e.blockedURI || 'inline'} ${e.sample}`))
;(window as unknown as { cspViolations: string[] }).cspViolations = violations

type GroupData = { name: string; tags: string[] }
type GroupNode = Node<GroupData, 'group'>

/** A group as the canvas will draw it: its name, its tags in order, a handle per tag that may open a group, one to be opened. */
function GroupBox({ data }: NodeProps<GroupNode>) {
  return (
    <div className="group-box">
      <Handle type="target" position={Position.Left} />
      <div className="group-name">{data.name}</div>
      {data.tags.map((t) => (
        <div key={t} className="tag-row">
          {t}
          <Handle type="source" id={t} position={Position.Right} />
        </div>
      ))}
    </div>
  )
}

const nodeTypes = { group: GroupBox }
const initialNodes: GroupNode[] = [
  { id: 'positions', type: 'group', position: { x: 0, y: 0 }, data: { name: 'Positions', tags: ['Pipefitter', 'Steel Fitter', 'Welder'] } },
  { id: 'level', type: 'group', position: { x: 300, y: 0 }, data: { name: 'Level', tags: ['1st', '1.5', '2nd'] } },
  { id: 'pf_skills', type: 'group', position: { x: 300, y: 180 }, data: { name: 'Pipefitter Skills', tags: ['Iso Drawing', 'Tack Welding'] } },
  { id: 'methods', type: 'group', position: { x: 600, y: 180 }, data: { name: 'Methods', tags: ['MMA', 'MIG/MAG', 'TIG'] } },
]
const initialEdges: Edge[] = [
  { id: 'e1', source: 'positions', sourceHandle: 'Pipefitter', target: 'level' },
  { id: 'e2', source: 'positions', sourceHandle: 'Pipefitter', target: 'pf_skills' },
  { id: 'e3', source: 'pf_skills', sourceHandle: 'Tack Welding', target: 'methods' },
]

function Spike() {
  const [nodes, , onNodesChange] = useNodesState(initialNodes)
  const [edges, setEdges, onEdgesChange] = useEdgesState(initialEdges)
  const [moved, setMoved] = useState('')
  const [seen, setSeen] = useState<string[]>([])
  useEffect(() => {
    const id = setInterval(() => setSeen([...violations]), 500)
    return () => clearInterval(id)
  }, [])
  return (
    <main>
      <h1>xyflow under style-src 'self'</h1>
      <p id="violations" data-count={seen.length}>
        {seen.length === 0 ? 'No violation' : seen.join(' | ')}
      </p>
      <p id="moved">{moved}</p>
      <div className="canvas">
        <ReactFlow
          nodes={nodes}
          edges={edges}
          nodeTypes={nodeTypes}
          onNodesChange={onNodesChange}
          onEdgesChange={onEdgesChange}
          onConnect={(c) => setEdges((es) => addEdge(c, es))}
          onNodeDragStop={(_, n) => setMoved(`${n.id} at ${Math.round(n.position.x)},${Math.round(n.position.y)}`)}
          fitView
        >
          <Background />
          <Controls />
          <MiniMap />
        </ReactFlow>
      </div>
      <p id="edges">{edges.length} edges</p>
    </main>
  )
}

const root = document.getElementById('root')
if (root) {
  createRoot(root).render(
    <StrictMode>
      <Spike />
    </StrictMode>,
  )
}
