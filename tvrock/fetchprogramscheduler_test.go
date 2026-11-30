package tvrock

import (
	"testing"
	"time"
)

func TestIsInFetchProgramScheduleHours(t *testing.T) {
	loc := time.Local
	tests := []struct {
		name  string
		hour  int
		hours []int
		want  bool
	}{
		{name: "inside configured hour", hour: 7, hours: []int{7, 8}, want: true},
		{name: "at configured hour start", hour: 7, hours: []int{7}, want: true},
		{name: "at next hour after range", hour: 9, hours: []int{7, 8}, want: false},
		{name: "unconfigured hour", hour: 8, hours: []int{7}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := time.Date(2026, 8, 10, tt.hour, 0, 0, 0, loc)
			if got := isInFetchProgramScheduleHours(now, tt.hours); got != tt.want {
				t.Fatalf("isInFetchProgramScheduleHours(%v, %v) = %t, want %t", now, tt.hours, got, tt.want)
			}
		})
	}
}

func TestHasFetchProgramScheduleInRange(t *testing.T) {
	now := time.Date(2026, 8, 10, 7, 3, 0, 0, time.Local)
	rangeStart := time.Date(2026, 8, 10, 7, 0, 0, 0, time.Local)
	rangeEnd := time.Date(2026, 8, 10, 8, 0, 0, 0, time.Local)

	schedules := []*RecordingSchedule{
		{
			DeviceID:    "REC08",
			CustomComID: "FetchProgramBS",
			Validate:    true,
			Complete:    false,
			StartTime:   time.Date(2026, 8, 10, 7, 0, 0, 0, time.Local).Unix(),
			EndTime:     time.Date(2026, 8, 10, 7, 30, 0, 0, time.Local).Unix(),
		},
	}

	if !hasFetchProgramScheduleInRange("FetchProgramBS", schedules, rangeStart, rangeEnd, now.Unix()) {
		t.Fatal("active fetch schedule in the same range was not detected")
	}

	if hasFetchProgramScheduleInRange("FetchProgramCS", schedules, rangeStart, rangeEnd, now.Unix()) {
		t.Fatal("different fetch schedule type was detected")
	}
}

func TestHasFetchProgramScheduleInRangeKeepsCompletedFetchAndIgnoresExpiredPendingFetch(t *testing.T) {
	now := time.Date(2026, 8, 10, 8, 1, 0, 0, time.Local)
	rangeStart := time.Date(2026, 8, 10, 7, 0, 0, 0, time.Local)
	rangeEnd := time.Date(2026, 8, 10, 8, 0, 0, 0, time.Local)

	schedules := []*RecordingSchedule{
		{
			DeviceID:    "REC08",
			CustomComID: "FetchProgramBS",
			Validate:    true,
			Complete:    false,
			StartTime:   time.Date(2026, 8, 10, 7, 0, 0, 0, time.Local).Unix(),
			EndTime:     time.Date(2026, 8, 10, 7, 30, 0, 0, time.Local).Unix(),
		},
		{
			DeviceID:    "REC07",
			CustomComID: "FetchProgramBS",
			Validate:    true,
			Complete:    true,
			StartTime:   time.Date(2026, 8, 10, 7, 30, 0, 0, time.Local).Unix(),
			EndTime:     time.Date(2026, 8, 10, 8, 0, 0, 0, time.Local).Unix(),
		},
	}

	if !hasFetchProgramScheduleInRange("FetchProgramBS", schedules, rangeStart, rangeEnd, now.Unix()) {
		t.Fatal("completed fetch should cover the original window after its scheduled end")
	}
	if hasFetchProgramScheduleInRange("FetchProgramBS", schedules[:1], rangeStart, rangeEnd, now.Unix()) {
		t.Fatal("expired pending fetch should not block a replacement")
	}
}

func TestEnsureFetchProgramSchedulesFillsOnlyMissingFetchesDuringWindow(t *testing.T) {
	oldFetch, oldStations := configure.FetchProgram, station.Cache
	t.Cleanup(func() { configure.FetchProgram, station.Cache = oldFetch, oldStations })
	configure.FetchProgram = FetchProgram{
		ScheduleHours: []int{7, 8}, ScheduleDuration: 1800, SearchStep: 30,
		ScheduleTS: true, ScheduleBS: true, ScheduleCS: true,
		DeviceOrderTS: []string{"REC01"}, DeviceOrderBS: []string{"REC02"}, DeviceOrderCS: []string{"REC03"},
	}
	station.Cache = map[uint]*TvStation{
		1: {Sid: 1, Tsp: uint(TuningSpaceTS), FetchProgram: true},
		2: {Sid: 2, Tsp: uint(TuningSpaceBS), FetchProgram: true},
		3: {Sid: 3, Tsp: uint(TuningSpaceCS), FetchProgram: true},
	}
	begin := time.Date(2026, 8, 10, 7, 0, 0, 0, time.Local)
	windowEnd := begin.Add(2 * time.Hour)

	for _, tc := range []struct {
		name    string
		now     time.Time
		wantNew bool
	}{
		{name: "empty slot after recording", now: begin.Add(70 * time.Minute), wantNew: true},
		{name: "too little time remains", now: begin.Add(105 * time.Minute)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newDeviceAssignmentTestScheduler(t)
			finishedTS := deviceAssignmentTestSchedule(begin.Unix())
			finishedTS.CustomComID, finishedTS.Complete = "FetchProgramTS", true
			insertDeviceAssignmentTestSchedule(t, s, finishedTS)
			pendingBS := deviceAssignmentTestSchedule(begin.Add(80 * time.Minute).Unix())
			pendingBS.CustomComID, pendingBS.DeviceID = "FetchProgramBS", "REC02"
			insertDeviceAssignmentTestSchedule(t, s, pendingBS)
			expiredCS := deviceAssignmentTestSchedule(begin.Unix())
			expiredCS.CustomComID, expiredCS.DeviceID = "FetchProgramCS", "REC03"
			insertDeviceAssignmentTestSchedule(t, s, expiredCS)

			recordingEnd := begin.Add(75 * time.Minute)
			recording := deviceAssignmentTestSchedule(recordingEnd.Add(-30 * time.Minute).Unix())
			recording.DeviceID = "REC03"
			insertDeviceAssignmentTestSchedule(t, s, recording)

			for range 2 {
				if err := s.ensureFetchProgramSchedules(tc.now); err != nil {
					t.Fatal(err)
				}
			}
			got, err := s.GetSchedules(CurrentSlot, begin, windowEnd.Add(24*time.Hour), 0)
			if err != nil {
				t.Fatal(err)
			}
			// The original rows survive restart. Only CS can get a replacement.
			count := 0
			for _, sch := range got {
				switch sch.ID {
				case finishedTS.ID, pendingBS.ID, expiredCS.ID, recording.ID:
					continue
				}
				count++
				if sch.CustomComID != "FetchProgramCS" || sch.DeviceID != "REC03" ||
					sch.StartTime != recordingEnd.Unix() || sch.EndTime != recordingEnd.Add(30*time.Minute).Unix() || sch.Complete {
					t.Fatalf("unexpected replacement: %+v", sch)
				}
			}
			wantCount := 4
			if tc.wantNew {
				wantCount++
			}
			if len(got) != wantCount || count != wantCount-4 {
				t.Fatalf("schedules=%d replacements=%d, want %d schedules", len(got), count, wantCount)
			}
		})
	}
}

func TestFetchProgramStatusTracksAcquisition(t *testing.T) {
	s := newDeviceAssignmentTestScheduler(t)
	now := Now()
	expired := deviceAssignmentTestSchedule(now.Add(-time.Hour).Unix())
	expired.CustomComID = "FetchProgramBS"
	fetch := deviceAssignmentTestSchedule(now.Unix())
	fetch.CustomComID = "FetchProgramTS"
	ids, err := s.insertSchedules(CurrentSlot, expired, fetch)
	if err != nil || len(ids) != 2 {
		t.Fatalf("insert schedules: ids=%v, err=%v", ids, err)
	}
	job := &RecordingJob{ID: ids[1], Status: JobNone, CustomComID: fetch.CustomComID}
	oldJobs := tasks.Job
	t.Cleanup(func() { tasks.Job = oldJobs })
	tasks.Job = map[uint64]*RecordingJob{job.ID: job}

	check := func(ids []uint64, want string) {
		t.Helper()
		status, err := s.fetchProgramStatus(ids, now)
		if err != nil || status.Status != want {
			t.Fatalf("status=%+v, err=%v, want %q", status, err, want)
		}
	}
	check(nil, "idle")
	check(ids[:1], "unavailable")
	check(ids, "pending")
	status, err := s.fetchProgramStatus(ids, now)
	deadline := time.Unix(fetch.EndTime, 0)
	if err != nil || status.WaitMilliseconds != deadline.Sub(now).Milliseconds()+1 {
		t.Fatalf("unexpected wait before expiry: %+v, %v", status, err)
	}
	status, err = s.fetchProgramStatus(ids, deadline)
	if err != nil || status.Status != "unavailable" || status.WaitMilliseconds != 0 {
		t.Fatalf("unexpected status at expiry: %+v, %v", status, err)
	}
	job.setStatus(JobBoot)
	check(nil, "pending")
	job.setStatus(JobRecordStart)
	check(nil, "running")
	check(ids, "running")
	if err := s.Complete(CurrentSlot, job.ID); err != nil {
		t.Fatal(err)
	}
	delete(tasks.Job, job.ID)
	check(ids, "finished")
	check(nil, "idle")
}

func TestShouldKeepFetchProgramScheduleRequiresActiveTaskOrCurrentRecording(t *testing.T) {
	oldJobs := tasks.Job
	defer func() {
		tasks.Job = oldJobs
	}()

	now := time.Date(2026, 8, 10, 7, 3, 0, 0, time.Local).Unix()
	sch := &RecordingSchedule{
		ID:        123,
		DeviceID:  "REC08",
		Validate:  true,
		Complete:  false,
		StartTime: time.Date(2026, 8, 10, 7, 0, 0, 0, time.Local).Unix(),
		EndTime:   time.Date(2026, 8, 10, 7, 30, 0, 0, time.Local).Unix(),
		IdleTime:  30,
		ReadyTime: 15,
		TailTime:  0,
	}
	s := &Scheduler{CurrentRecording: map[string]*RecordingSchedule{}}

	tasks.Job = map[uint64]*RecordingJob{}
	if s.shouldKeepFetchProgramSchedule(sch, now) {
		t.Fatal("stale active-time fetch schedule without a task should not be kept")
	}

	tasks.Job[sch.ID] = &RecordingJob{ID: sch.ID, DeviceID: sch.DeviceID}
	if !s.shouldKeepFetchProgramSchedule(sch, now) {
		t.Fatal("fetch schedule with an active task should be kept")
	}

	tasks.Job = map[uint64]*RecordingJob{}
	s.CurrentRecording[sch.DeviceID] = sch
	if !s.shouldKeepFetchProgramSchedule(sch, now) {
		t.Fatal("fetch schedule with current recording ownership should be kept")
	}
}

func TestShouldKeepFetchProgramScheduleKeepsFutureTask(t *testing.T) {
	oldJobs := tasks.Job
	defer func() {
		tasks.Job = oldJobs
	}()

	now := time.Date(2026, 8, 10, 18, 59, 0, 0, time.Local).Unix()
	sch := &RecordingSchedule{
		ID:        456,
		DeviceID:  "REC04",
		Validate:  true,
		Complete:  false,
		StartTime: time.Date(2026, 8, 11, 7, 0, 0, 0, time.Local).Unix(),
		EndTime:   time.Date(2026, 8, 11, 7, 30, 0, 0, time.Local).Unix(),
		IdleTime:  30,
		TailTime:  0,
	}
	s := &Scheduler{CurrentRecording: map[string]*RecordingSchedule{}}

	tasks.Job = map[uint64]*RecordingJob{
		sch.ID: {ID: sch.ID, DeviceID: sch.DeviceID},
	}

	if !s.shouldKeepFetchProgramSchedule(sch, now) {
		t.Fatal("future fetch schedule with an active task should be kept")
	}
}
