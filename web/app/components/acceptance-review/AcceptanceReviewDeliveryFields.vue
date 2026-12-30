<script setup lang="ts">
/** Names a review and places its delivery among the others. */
const delivery = defineModel<DeliveryInput>({ required: true })

function change(changes: Partial<DeliveryInput>) {
  delivery.value = { ...delivery.value, ...changes }
}
</script>

<template>
  <div class="space-y-4">
    <UFormField label="Name" name="name">
      <UInput
        :model-value="delivery.name"
        autocomplete="off"
        placeholder="Spring release"
        class="w-full"
        @update:model-value="(name) => change({ name: String(name) })"
      />
    </UFormField>
    <div class="flex flex-wrap gap-4">
      <UFormField label="Version" name="releaseVersion" hint="Optional">
        <UInput
          :model-value="delivery.releaseVersion"
          autocomplete="off"
          class="w-44"
          @update:model-value="(version) => change({ releaseVersion: String(version) })"
        />
      </UFormField>
      <UFormField label="Phase" name="phase" hint="Optional">
        <UInput
          :model-value="delivery.phase"
          autocomplete="off"
          class="w-44"
          @update:model-value="(phase) => change({ phase: String(phase) })"
        />
      </UFormField>
    </div>
    <div class="flex flex-wrap items-start gap-4">
      <UFormField
        label="Delivery Sequence"
        name="deliverySequence"
        hint="Optional"
        help="Name one for a parallel release. Empty is the main one."
      >
        <UInput
          :model-value="delivery.deliverySequence"
          autocomplete="off"
          class="w-60"
          @update:model-value="(sequence) => change({ deliverySequence: String(sequence) })"
        />
      </UFormField>
      <UFormField label="Delivery Order" name="deliveryOrder" help="Higher is later.">
        <UInput
          :model-value="delivery.deliveryOrder"
          type="number"
          :min="1"
          :max="reviewLimits.deliveryOrder"
          class="w-32"
          @update:model-value="(order) => change({ deliveryOrder: Number(order) })"
        />
      </UFormField>
    </div>
  </div>
</template>
