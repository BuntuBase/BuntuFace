<script setup lang="ts">
import type { ChartConfig } from "@/components/ui/chart"
import type { DayPoint } from "@/types"
import { CurveType } from "@unovis/ts"
import { VisArea, VisAxis, VisLine, VisXYContainer } from "@unovis/vue"
import { computed } from "vue"
import {
  ChartContainer,
  ChartCrosshair,
  ChartLegendContent,
  ChartTooltip,
  ChartTooltipContent,
  componentToString,
} from "@/components/ui/chart"
import { shortDate } from "@/lib/format"

const props = defineProps<{ series: DayPoint[] }>()

const chartConfig = {
  success: { label: "Berhasil", color: "var(--chart-2)" },
  errors: { label: "Error", color: "var(--destructive)" },
  rate_limited: { label: "Ditolak limit", color: "oklch(0.769 0.188 70.08)" },
} satisfies ChartConfig

type Row = { i: number, date: string, success: number, errors: number, rate_limited: number }

const data = computed<Row[]>(() => props.series.map((p, i) => ({ i, ...p })))
const keys = ["success", "errors", "rate_limited"] as const
const colors = keys.map(k => chartConfig[k].color)
const yMax = computed(() => Math.max(4, ...data.value.map(d => d.success + d.errors + d.rate_limited)))

const labelOf = (x: number | Date) => {
  const row = data.value[Math.round(Number(x))]
  return row ? shortDate(row.date) : ""
}
const tooltip = componentToString(chartConfig, ChartTooltipContent, { labelFormatter: labelOf })

const svgDefs = keys.map(k => `
  <linearGradient id="fill-${k}" x1="0" y1="0" x2="0" y2="1">
    <stop offset="5%" stop-color="var(--color-${k})" stop-opacity="0.7" />
    <stop offset="95%" stop-color="var(--color-${k})" stop-opacity="0.05" />
  </linearGradient>`).join("")
</script>

<template>
  <ChartContainer :config="chartConfig" class="aspect-auto h-[260px] w-full" :cursor="false">
    <VisXYContainer :data="data" :svg-defs="svgDefs" :margin="{ left: 4, right: 8 }" :y-domain="[0, yMax]">
      <VisArea
        :x="(d: Row) => d.i"
        :y="keys.map(k => (d: Row) => d[k])"
        :color="(_: Row, i: number) => `url(#fill-${keys[i]})`"
        :opacity="0.9"
        :curve-type="CurveType.MonotoneX"
      />
      <VisLine
        :x="(d: Row) => d.i"
        :y="[(d: Row) => d.success, (d: Row) => d.success + d.errors, (d: Row) => d.success + d.errors + d.rate_limited]"
        :color="(_: Row, i: number) => colors[i]"
        :line-width="1.5"
        :curve-type="CurveType.MonotoneX"
      />
      <VisAxis
        type="x"
        :x="(d: Row) => d.i"
        :tick-line="false"
        :domain-line="false"
        :grid-line="false"
        :num-ticks="Math.min(8, data.length)"
        :tick-format="(x: number) => labelOf(x)"
      />
      <VisAxis type="y" :num-ticks="4" :tick-line="false" :domain-line="false" :tick-format="(y: number) => Number.isInteger(y) ? String(y) : ''" />
      <ChartTooltip />
      <ChartCrosshair :template="tooltip" :color="(_: Row, i: number) => colors[i]" />
    </VisXYContainer>
    <ChartLegendContent />
  </ChartContainer>
</template>
