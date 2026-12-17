'use client'

import { Loader2 } from 'lucide-react'

import { Button } from '@/components/ui/button'

// Rime's model has no tools or live data, so suggest questions about Agora voice
// agents rather than lookups such as the weather or the news.
const OPENERS = [
  'How does an Agora voice agent work?',
  "What's the difference between speech-to-speech and a cascading pipeline?",
  'Which vendors can I use?',
] as const

type QuickstartPreCallCardProps = {
  isLoading: boolean
  error: string | null
  onStartConversation: () => void
}

export function QuickstartPreCallCard({ isLoading, error, onStartConversation }: QuickstartPreCallCardProps) {
  return (
    <div
      className="mx-auto flex w-[min(92vw,26.25rem)] animate-fade-up flex-col items-center rounded-[20px] border border-[#2b2b2b] px-10 py-10 text-center shadow-[0_10px_24px_rgba(0,0,0,0.28)]"
      style={{
        backgroundImage:
          'linear-gradient(164.988deg, rgba(54,54,54,0.2) 1.0596%, rgba(0,0,0,0) 96.089%), linear-gradient(90deg, rgb(16,16,16) 0%, rgb(16,16,16) 100%)',
      }}
    >
      <h1 className="text-[28px] font-medium leading-[1.2] text-white">Try Agora&apos;s Voice Agent</h1>
      <p className="mt-[14px] text-sm font-medium leading-6 text-muted-foreground">
        A speech-to-speech conversation on Rime Prism, built on Agora&apos;s Conversational AI Engine.
      </p>
      <div className="mt-6 w-full text-left">
        <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Try saying</p>
        <ul className="mt-2 space-y-1 text-sm leading-6 text-[#e7e7e7]">
          {OPENERS.map((opener) => (
            <li key={opener}>&ldquo;{opener}&rdquo;</li>
          ))}
        </ul>
      </div>

      <Button
        onClick={onStartConversation}
        disabled={isLoading}
        className="mt-8 h-10 w-full rounded-lg border border-primary bg-primary text-sm font-medium text-black hover:border-white hover:bg-white hover:text-black disabled:hover:border-primary disabled:hover:bg-primary disabled:hover:text-black"
        aria-label={isLoading ? 'Starting conversation with AI agent' : 'Start conversation with AI agent'}
      >
        {isLoading ? (
          <>
            <Loader2 className="h-4 w-4 animate-spin" />
            Starting...
          </>
        ) : (
          'Start Conversation'
        )}
      </Button>
      {error ? <p className="mt-3 text-xs text-destructive">{error}</p> : null}
    </div>
  )
}
