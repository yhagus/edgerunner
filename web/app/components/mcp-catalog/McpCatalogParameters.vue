<script setup lang="ts">
import type { Schemas } from '~/api/api-client'

/** A parameter with a key that stays the same while others are removed. */
export type EditableParameter = Schemas['McpParameter'] & { key: string }

const parameters = defineModel<EditableParameter[]>({ required: true })

const maxParameters = 30

function handleAdd() {
  parameters.value.push({
    key: crypto.randomUUID(),
    name: '',
    description: '',
    secret: false,
    required: false,
    defaultValue: '',
  })
}

/** Everyone who reads the catalog sees a default value, so a secret has none. */
function handleSecretChange(parameter: EditableParameter) {
  if (parameter.secret) parameter.defaultValue = ''
}
</script>

<template>
  <section aria-labelledby="parameters-heading" class="space-y-3">
    <div>
      <h3 id="parameters-heading" class="font-medium text-highlighted">Parameters</h3>
      <p class="text-sm text-muted">
        Settings that each user fills in. The server receives them as environment variables named
        <code class="font-mono text-xs">MCP_PARAM_</code> plus the parameter's name.
      </p>
    </div>

    <fieldset
      v-for="(parameter, index) in parameters"
      :key="parameter.key"
      class="space-y-3 rounded-md border border-default p-3"
    >
      <legend class="sr-only">Parameter {{ index + 1 }}</legend>
      <div class="flex items-start gap-2">
        <UFormField label="Name" :name="`parameters.${index}.name`" class="flex-1">
          <UInput
            v-model="parameter.name"
            placeholder="API_TOKEN"
            autocomplete="off"
            spellcheck="false"
            class="w-full"
            :ui="{ base: 'font-mono' }"
          />
        </UFormField>
        <UButton
          icon="i-lucide-trash-2"
          color="neutral"
          variant="ghost"
          class="mt-6"
          :aria-label="`Remove parameter ${index + 1}`"
          @click="parameters.splice(index, 1)"
        />
      </div>
      <UFormField label="Description" :name="`parameters.${index}.description`">
        <UInput v-model="parameter.description" autocomplete="off" class="w-full" />
      </UFormField>
      <div class="flex flex-wrap gap-x-6 gap-y-3">
        <UCheckbox
          v-model="parameter.required"
          label="Required"
          description="The server does not run without a value"
        />
        <UCheckbox
          v-model="parameter.secret"
          label="Secret"
          description="Never shown again once saved"
          @change="handleSecretChange(parameter)"
        />
      </div>
      <UFormField
        v-if="!parameter.secret"
        label="Default value"
        :name="`parameters.${index}.defaultValue`"
        help="Used when a user enters nothing. Every user can read it."
      >
        <UInput v-model="parameter.defaultValue" autocomplete="off" class="w-full" />
      </UFormField>
    </fieldset>

    <UButton
      label="Add parameter"
      icon="i-lucide-plus"
      color="neutral"
      variant="outline"
      :disabled="parameters.length >= maxParameters"
      @click="handleAdd"
    />
  </section>
</template>
