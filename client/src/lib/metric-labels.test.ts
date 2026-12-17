import assert from 'node:assert/strict'
import { test } from 'node:test'

import { describeMetric, formatMetricName } from './metric-labels'

test('ttfb is labelled TTFB and never as latency', () => {
  const label = describeMetric({ name: 'ttfb', value: 418.6 })
  assert.equal(label.text, 'TTFB 419ms')
  assert.doesNotMatch(label.text, /latency/i)
  assert.match(label.title, /not end-to-end latency/)
})

test('metric names are matched case-insensitively', () => {
  assert.equal(describeMetric({ name: ' TTFB ', value: 10 }).text, 'TTFB 10ms')
})

test('unknown metrics fall back to a readable name', () => {
  const label = describeMetric({ name: 'first_audio-ms', value: 12 })
  assert.equal(label.text, 'first audio ms 12ms')
  assert.equal(label.title, 'first audio ms, as reported by the agent.')
})

test('non-finite values render as 0', () => {
  assert.equal(describeMetric({ name: 'ttfb', value: Number.NaN }).text, 'TTFB 0ms')
})

test('formatMetricName replaces separators', () => {
  assert.equal(formatMetricName('time_to-first'), 'time to first')
})
