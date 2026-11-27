<template>
  <div class="view-loading" aria-busy="true" aria-live="polite">
    <div class="view-loading__title"></div>
    <div class="view-loading__subtitle"></div>
    <div class="view-loading__surface">
      <span v-for="index in 4" :key="index"></span>
    </div>
  </div>
</template>
