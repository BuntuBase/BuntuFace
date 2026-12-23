<script setup lang="ts">
import { Card, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card"

defineProps<{ label: string, value: string, hint?: string }>()
</script>

<template>
  <Card class="@container/card from-primary/5 to-card bg-gradient-to-t shadow-xs dark:bg-card">
    <CardHeader>
      <CardDescription>{{ label }}</CardDescription>
      <CardTitle class="text-2xl font-semibold tabular-nums @[250px]/card:text-3xl">
        {{ value }}
      </CardTitle>
    </CardHeader>
    <CardFooter v-if="hint || $slots.default" class="text-muted-foreground flex-col items-start gap-1.5 text-sm">
      <slot>{{ hint }}</slot>
    </CardFooter>
  </Card>
</template>
