<script setup lang="ts">
import {
  CodeBlock,
  CodeBlockActions,
  CodeBlockContent,
  CodeBlockCopyButton,
  CodeBlockHeader,
  CodeBlockTitle,
} from "@/components/ui/code-block"

defineProps<{ title: string, code: string }>()
</script>

<template>
  <CodeBlock size="sm">
    <CodeBlockHeader>
      <CodeBlockTitle>{{ title }}</CodeBlockTitle>
      <CodeBlockActions>
        <CodeBlockCopyButton :value="code" />
      </CodeBlockActions>
    </CodeBlockHeader>
    <CodeBlockContent>{{ code }}</CodeBlockContent>
  </CodeBlock>
</template>
