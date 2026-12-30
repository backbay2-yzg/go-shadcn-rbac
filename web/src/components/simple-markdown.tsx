/** 轻量安全 Markdown 渲染（仅输出纯 React 文本节点，无 HTML 注入风险） */
export function SimpleMarkdown({ content }: { content: string }) {
  const lines = (content || '').split('\n')
  return (
    <div className='space-y-2 text-sm leading-relaxed'>
      {lines.map((line, i) => {
        const trimmed = line.trim()
        if (!trimmed) return <div key={i} className='h-1' />
        if (trimmed.startsWith('### ')) {
          return (
            <h4 key={i} className='text-sm font-semibold'>
              {trimmed.slice(4)}
            </h4>
          )
        }
        if (trimmed.startsWith('## ')) {
          return (
            <h3 key={i} className='text-base font-semibold'>
              {trimmed.slice(3)}
            </h3>
          )
        }
        if (trimmed.startsWith('# ')) {
          return (
            <h2 key={i} className='text-lg font-bold'>
              {trimmed.slice(2)}
            </h2>
          )
        }
        if (trimmed.startsWith('- ') || trimmed.startsWith('* ')) {
          return (
            <div key={i} className='flex gap-2 ps-2'>
              <span>•</span>
              <span>{trimmed.slice(2)}</span>
            </div>
          )
        }
        return (
          <p key={i} className='whitespace-pre-wrap'>
            {line}
          </p>
        )
      })}
    </div>
  )
}
