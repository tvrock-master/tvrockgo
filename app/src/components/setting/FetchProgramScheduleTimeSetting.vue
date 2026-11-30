<template>
  <div class="tab-full-height">
    <v-card-text>
      <v-subheader>番組情報取得時刻</v-subheader>
      <v-row dense>
        <v-col
        v-for="hour in hours"
        :key="hour"
        cols="6"
        sm="4"
        md="3"
        lg="2"
        >
          <v-switch
          :input-value="selectedHours.indexOf(hour) >= 0"
          :label="hour + '時'"
          :disabled="loading"
          dense
          hide-details
          @change="changeHour(hour)"
          >
          </v-switch>
        </v-col>
      </v-row>
      <v-divider class="my-4"></v-divider>
      <v-row justify="center">
        <v-btn
        color="primary"
        :loading="immediateLoading"
        :disabled="immediateDisabled"
        :aria-label="immediateLoading ? '番組情報取得の開始待ち' : null"
        :aria-busy="immediateLoading"
        @click="fetchProgramImmediately"
        >
          {{ immediateStatus === 'running' ? '番組情報取得中です' : '即時番組情報取得' }}
          <template v-slot:loader>
            <v-progress-circular :size="24" :width="3" indeterminate color="#f0f0f0" />
          </template>
        </v-btn>
      </v-row>
      <p v-if="immediateError" class="text-center error--text mt-4 mb-0" role="alert">{{ immediateError }}</p>
      <p v-else-if="immediateStatusFailed" class="text-center error--text mt-4 mb-0" role="alert">番組情報取得の状態を確認できませんでした。</p>
    </v-card-text>
  </div>
</template>

<script>
  import axios from 'axios'
  import utility from '../../utility.js';

  export default {
    name: 'FetchProgramScheduleTimeSetting',

    props: [
        'api',
        'active',
        'statusRevision',
    ],

    data() {
        return {
          hours: Array.from({ length: 24 }, (v, i) => i),
          selectedHours: [],
          loading: false,
          immediateStatus: 'checking',
          immediateIDs: [],
          immediateSubmitting: false,
          immediateStatusLoading: false,
          immediateError: '',
          immediateStatusFailed: false,
          immediateRequest: new AbortController(),
          immediateDeadlineTimer: null,
        }
    },

    computed: {
      immediateLoading() {
        return this.immediateSubmitting || this.immediateStatus === 'pending';
      },
      immediateDisabled() {
        return this.loading || this.immediateSubmitting || this.immediateStatus !== 'idle';
      },
    },

    created() {
      this.load();
      this.refreshImmediateStatus();
    },

    beforeDestroy() {
      clearTimeout(this.immediateDeadlineTimer);
      this.immediateRequest.abort();
    },

    watch: {
      active(value) {
        if (value) {
          if (this.immediateStatus === 'idle') this.immediateStatus = 'checking';
          this.refreshImmediateStatus();
        } else {
          clearTimeout(this.immediateDeadlineTimer);
        }
      },
      statusRevision() {
        return this.refreshImmediateStatus();
      },
    },

    methods: {
      load() {
        if (!this.api.fetchProgramSchedule) {
          return;
        }

        this.loading = true;
        axios.get(this.api.fetchProgramSchedule).then(res => {
          this.selectedHours = this.normalizeHours(res.data.hours || []);
        }).catch(err => {
          utility.err(`request fetch program schedule setting error: ${err}`);
        }).finally(() => {
          this.loading = false;
        });
      },

      changeHour(hour) {
        const next = this.selectedHours.slice();
        const index = next.indexOf(hour);
        if (index >= 0) {
          next.splice(index, 1);
        } else {
          next.push(hour);
        }

        this.selectedHours = this.normalizeHours(next);
        this.save();
      },

      save() {
        this.loading = true;
        axios.put(this.api.fetchProgramSchedule, {
          hours: this.selectedHours,
        }).then(res => {
          this.selectedHours = this.normalizeHours(res.data.hours || []);
        }).catch(err => {
          utility.err(`update fetch program schedule setting error: ${err}`);
          this.load();
        }).finally(() => {
          this.loading = false;
        });
      },

      normalizeHours(hours) {
        return hours
          .filter(hour => hour >= 0 && hour <= 23)
          .filter((hour, index, self) => self.indexOf(hour) === index)
          .sort((a, b) => a - b);
      },

      async fetchProgramImmediately() {
        if (!this.api.fetchProgramSchedule || this.immediateDisabled) {
          return;
        }

        this.immediateSubmitting = true;
        this.immediateError = '';
        const url = this.api.fetchProgramSchedule + '/immediate';
        const options = { signal: this.immediateRequest.signal, timeout: 10000 };
        try {
          const { data } = await axios.post(url, null, options);
          if (options.signal.aborted) return;
          if (data.ids.length) {
            this.immediateIDs = data.ids;
            this.immediateStatus = 'pending';
          } else {
            this.immediateError = '番組情報取得の予約を作成できませんでした。';
          }
        } catch (err) {
          if (options.signal.aborted) return;
          utility.err(`request immediate fetch program schedule error: ${err}`);
          this.immediateError = '番組情報取得をリクエストできませんでした。';
        } finally {
          this.immediateSubmitting = false;
        }
        await this.refreshImmediateStatus();
      },

      async refreshImmediateStatus() {
        if (!this.active || !this.api.fetchProgramSchedule || this.immediateStatusLoading || this.immediateSubmitting) return;

        const signal = this.immediateRequest.signal;
        if (signal.aborted) return;
        const ids = this.immediateIDs;
        const revision = this.statusRevision;
        const params = new URLSearchParams();
        ids.forEach(id => params.append('id', id));
        this.immediateStatusLoading = true;
        try {
          const { data } = await axios.get(this.api.fetchProgramSchedule + '/immediate', { params, signal, timeout: 10000 });
          if (signal.aborted || !this.active || this.immediateSubmitting || this.immediateIDs !== ids || this.statusRevision !== revision) return;
          this.immediateStatusFailed = false;
          clearTimeout(this.immediateDeadlineTimer);
          if (data.status === 'pending' || data.status === 'running') {
            this.immediateStatus = data.status;
            if (data.waitMilliseconds > 0) {
              // 未実行の予約が期限切れになった場合にも、状態を一度だけ確認する。
              this.immediateDeadlineTimer = setTimeout(this.refreshImmediateStatus, data.waitMilliseconds);
            }
            return;
          }
          if (data.status === 'unavailable') {
            this.immediateError = '予約した番組情報取得の終了を確認できませんでした。';
          }
          this.immediateIDs = [];
          this.immediateStatus = 'idle';
        } catch (err) {
          if (signal.aborted) return;
          if (!this.immediateStatusFailed) utility.err(`check immediate fetch program schedule error: ${err}`);
          this.immediateStatusFailed = true;
        } finally {
          this.immediateStatusLoading = false;
          if (!signal.aborted && (this.statusRevision !== revision || (this.immediateIDs.length && this.immediateIDs !== ids))) {
            this.refreshImmediateStatus();
          }
        }
      },
    },
  }
</script>

<style scoped>

.tab-full-height {
  min-height: 100%;
}

</style>
