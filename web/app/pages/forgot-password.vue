<script setup lang="ts">
definePageMeta({ layout: 'auth', signedOutOnly: true })
useHead({ title: 'Forgot password' })
</script>

<template>
  <div>
    <h1>Forgot password?</h1>
    <AuthMailRequest purpose="reset" />
    <p class="alternate"><ULink to="/login">Back to sign in</ULink></p>
  </div>
</template>
