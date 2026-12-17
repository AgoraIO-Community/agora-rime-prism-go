'use client'

import { describeMetric } from '@/lib/metric-labels'

export type QuickstartAgentMetric = {
  type: string
  name: string
  value: number
  timestamp: number
}

type QuickstartPipelineMetricsProps = {
  metrics: QuickstartAgentMetric[]
}

// Rime Prism is one speech-to-speech stage. Its `ttfb` metric is measured
// inside the agent, so it is shown as TTFB, never as end-to-end latency.
const PIPELINE = [{ key: 'mllm', label: 'Rime Prism', metricTypes: ['mllm', 'llm'] }] as const

export function QuickstartPipelineMetrics({ metrics }: QuickstartPipelineMetricsProps) {
  const latestByType = new Map<string, QuickstartAgentMetric>()
  for (const metric of metrics) {
    latestByType.set(metric.type.toLowerCase(), metric)
  }

  return (
    <div className="flex min-w-0 flex-wrap items-center gap-2">
      <span className="text-sm font-medium leading-6 text-muted-foreground">Pipeline</span>
      {PIPELINE.map((step, index) => {
        const metric = step.metricTypes.map((type) => latestByType.get(type)).find(Boolean)
        const label = metric ? describeMetric(metric) : null

        return (
          <div key={step.key} className="flex items-center gap-2">
            {index > 0 ? (
              <span className="text-xs text-muted-foreground" aria-hidden="true">
                /
              </span>
            ) : null}
            <span className="rounded-md border border-border bg-transparent px-2 py-0.5 text-xs font-semibold leading-4 text-foreground shadow-sm">
              {step.label}
              {metric && label ? (
                <span
                  className="ml-2 text-primary"
                  title={`${label.title} Reported at ${new Date(metric.timestamp).toLocaleTimeString()}.`}
                >
                  {label.text}
                </span>
              ) : null}
            </span>
          </div>
        )
      })}
    </div>
  )
}
