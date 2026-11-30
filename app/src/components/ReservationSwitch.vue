<template>
  <v-switch
    class="reservation-switch ma-0 pa-0"
    v-bind="$attrs"
    :input-value="pendingValue === null ? value : pendingValue"
    :readonly="pendingValue !== null"
    dense
    flat
    hide-details
    @change="change"
  />
</template>

<script>
export default {
  name: 'ReservationSwitch',
  inheritAttrs: false,
  props: {
    value: Boolean,
    requestChange: { type: Function, required: true },
  },
  data() {
    return { pendingValue: null };
  },
  methods: {
    async change(value) {
      if (this.pendingValue !== null) return;
      // Vuetify also keeps the user selection internally. Pass the requested
      // value through so clearing it restores the saved value on cancellation.
      this.pendingValue = value;
      try {
        await this.requestChange(value);
      } finally {
        this.pendingValue = null;
      }
    },
  },
};
</script>
