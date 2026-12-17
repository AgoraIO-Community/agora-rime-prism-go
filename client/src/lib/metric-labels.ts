/**
 * Labels for the metrics the agent publishes over RTM.
 *
 * Rime Prism reports `ttfb` (time to first byte) for each reply. It is
 * measured inside the agent pipeline, so it is not the end-to-end delay from
 * when you stop speaking to when you hear the reply. Keep the label and the
 * tooltip honest about that: do not call it latency.
 */

export type MetricLike = {
  name: string
  value: number
}

export type MetricLabel = {
  /** Short text shown in the pipeline badge, for example `TTFB 420ms`. */
  text: string
  /** Tooltip explaining what the number measures. */
  title: string
}

const KNOWN_METRICS: Record<string, { label: string; title: string }> = {
  ttfb: {
    label: 'TTFB',
    title:
      'Time to first byte of the reply, as reported inside the agent. It is not end-to-end latency: it excludes the time to detect that you stopped speaking and the network and playback time to your device.',
  },
}

export function formatMetricName(name: string): string {
  return name.replace(/[_-]+/g, ' ').trim()
}

export function describeMetric(metric: MetricLike): MetricLabel {
  const key = metric.name.trim().toLowerCase()
  const known = KNOWN_METRICS[key]
  const label = known?.label ?? formatMetricName(metric.name)
  const value = Number.isFinite(metric.value) ? Math.round(metric.value) : 0
  return {
    text: `${label} ${value}ms`,
    title: known?.title ?? `${label}, as reported by the agent.`,
  }
}
