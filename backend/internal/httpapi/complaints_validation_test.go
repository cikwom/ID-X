package httpapi

import "testing"

func validLocationRequest() complaintSubmissionRequest {
	return complaintSubmissionRequest{
		ReporterMode: "anonymous",
		AgencyUnknown: true,
		LocationType: "highway_road",
		OfficerIdentificationStatus: "unavailable",
		Narrative: "An officer stopped me and I want to document what happened.",
		EncounterDate: "2026-12-20",
		ApproximateTime: "14:30",
		IncidentTimezone: "Africa/Lagos",
		IncidentTimePrecision: "approximate",
		IncidentTimeSource: "reporter",
		LocationCaptureMethod: "unavailable",
	}
}

func TestComplaintLocationValidationAcceptsUnavailableAndManualLocations(t *testing.T) {
	for _, method := range []string{"unavailable", "manually_described"} {
		t.Run(method, func(t *testing.T) {
			input := validLocationRequest()
			input.LocationCaptureMethod = method
			if _, _, ok := input.validate(); !ok {
				t.Fatal("expected valid location provenance")
			}
		})
	}
}

func TestComplaintLocationValidationAcceptsGPSWithProvenance(t *testing.T) {
	input := validLocationRequest()
	accuracy := 18.5
	input.LocationCaptureMethod = "device_gps"
	input.IncidentLocation = &incidentLocationInput{
		Latitude: 9.0765, Longitude: 7.3986, AccuracyM: &accuracy,
		CapturedAt: "2026-12-20T14:31:00+01:00",
	}
	if _, _, ok := input.validate(); !ok {
		t.Fatal("expected valid GPS coordinates and provenance")
	}
}

func TestComplaintLocationValidationRejectsUnsafeOrIncompleteCoordinates(t *testing.T) {
	tests := map[string]func(*complaintSubmissionRequest){
		"latitude out of range": func(in *complaintSubmissionRequest) {
			a := 10.0
			in.LocationCaptureMethod = "device_gps"
			in.IncidentLocation = &incidentLocationInput{Latitude: 91, Longitude: 3, AccuracyM: &a, CapturedAt: "2026-12-20T14:31:00Z"}
		},
		"longitude out of range": func(in *complaintSubmissionRequest) {
			a := 10.0
			in.LocationCaptureMethod = "device_gps"
			in.IncidentLocation = &incidentLocationInput{Latitude: 6, Longitude: 181, AccuracyM: &a, CapturedAt: "2026-12-20T14:31:00Z"}
		},
		"GPS accuracy missing": func(in *complaintSubmissionRequest) {
			in.LocationCaptureMethod = "device_gps"
			in.IncidentLocation = &incidentLocationInput{Latitude: 6, Longitude: 3, CapturedAt: "2026-12-20T14:31:00Z"}
		},
		"GPS capture time invalid": func(in *complaintSubmissionRequest) {
			a := 10.0
			in.LocationCaptureMethod = "device_gps"
			in.IncidentLocation = &incidentLocationInput{Latitude: 6, Longitude: 3, AccuracyM: &a, CapturedAt: "yesterday"}
		},
		"map pin must not claim GPS accuracy": func(in *complaintSubmissionRequest) {
			a := 10.0
			in.LocationCaptureMethod = "map_pin"
			in.IncidentLocation = &incidentLocationInput{Latitude: 6, Longitude: 3, AccuracyM: &a}
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			input := validLocationRequest()
			mutate(&input)
			if _, _, ok := input.validate(); ok {
				t.Fatal("expected invalid location to be rejected")
			}
		})
	}
}

func TestComplaintIncidentTimeValidationRejectsUnknownTimezoneAndInconsistentPrecision(t *testing.T) {
	tests := map[string]func(*complaintSubmissionRequest){
		"unknown timezone": func(in *complaintSubmissionRequest) { in.IncidentTimezone = "Mars/Olympus" },
		"unknown precision with date": func(in *complaintSubmissionRequest) { in.IncidentTimePrecision = "unknown" },
		"exact precision without time": func(in *complaintSubmissionRequest) { in.IncidentTimePrecision = "exact"; in.ApproximateTime = "" },
		"unsupported precision": func(in *complaintSubmissionRequest) { in.IncidentTimePrecision = "estimated-ish" },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			input := validLocationRequest()
			mutate(&input)
			if _, _, ok := input.validate(); ok {
				t.Fatal("expected invalid incident time to be rejected")
			}
		})
	}
}

func TestComplaintIncidentTimeDefaultsToNigeriaTimezoneAndUnknown(t *testing.T) {
	input := validLocationRequest()
	input.EncounterDate = ""
	input.ApproximateTime = ""
	input.IncidentTimezone = ""
	input.IncidentTimePrecision = ""
	input.normalise()
	if input.IncidentTimezone != "Africa/Lagos" || input.IncidentTimePrecision != "unknown" {
		t.Fatalf("unexpected defaults: timezone=%q precision=%q", input.IncidentTimezone, input.IncidentTimePrecision)
	}
	if _, _, ok := input.validate(); !ok {
		t.Fatal("expected unknown incident time to be valid when date and time are absent")
	}
}
