package api

// The survey routes (port of backend/app/surveys_api.py). They only translate: the rules are in package surveys,
// who may see what in package visibility. Each request is one transaction: a refusal leaves nothing behind.

import (
	"cmp"
	"context"
	"database/sql"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
	"github.com/frankandreas/family-survey/backend-go/internal/auth"
	"github.com/frankandreas/family-survey/backend-go/internal/db"
	"github.com/frankandreas/family-survey/backend-go/internal/db/q"
	"github.com/frankandreas/family-survey/backend-go/internal/surveys"
	"github.com/frankandreas/family-survey/backend-go/internal/visibility"
)

type surveyPath struct {
	SurveyID string `path:"survey_id"`
}

type viewOut struct{ Body SurveyView }

// inTx runs fn in a transaction, committed when fn succeeds. The database has one connection: fn must use d only.
func (s *server) inTx(ctx context.Context, fn func(d *surveys.DB) error) error {
	d, err := surveys.Begin(ctx, s.DB, s.Now)
	if err != nil {
		return err
	}
	defer d.Rollback()
	if err := fn(d); err != nil {
		return err
	}
	return d.Commit()
}

func person(u q.User) PersonOut { return PersonOut{ID: u.ID, Name: u.Name, Color: color(u)} }

func apiTime(t db.NullTime) *Time {
	if !t.Valid {
		return nil
	}
	return &Time{t.V.Time}
}

func nullString(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}

func sections(given []SectionIn) []surveys.Section {
	out := make([]surveys.Section, 0, len(given))
	for _, s := range given {
		out = append(out, surveys.Section{Title: s.Title, Start: s.Start})
	}
	return out
}

func pairs[P PairIn | AgainPairIn](given []P) []surveys.Pair {
	out := []surveys.Pair{}
	for _, p := range given {
		switch p := any(p).(type) {
		case PairIn:
			out = append(out, surveys.Pair{PictureA: &p.PictureA, PictureB: &p.PictureB, LabelA: p.LabelA, LabelB: p.LabelB})
		case AgainPairIn:
			out = append(out, surveys.Pair{ItemID: p.ItemID, PictureA: &p.PictureA, PictureB: &p.PictureB, LabelA: p.LabelA, LabelB: p.LabelB})
		}
	}
	return out
}

// total is the active participants plus inactive ones who answered: those who lost access before answering can't
// hold the round up, but their answers still count.
func total(rnd *surveys.Round) int {
	n := 0
	for _, p := range rnd.Participants {
		if p.User.IsActive || submitted(rnd, p.UserID) {
			n++
		}
	}
	return n
}

func submitted(rnd *surveys.Round, userID int64) bool {
	return slices.ContainsFunc(rnd.Submissions, func(s q.Submission) bool { return s.UserID == userID })
}

func isParticipant(rnd *surveys.Round, userID int64) bool {
	return slices.ContainsFunc(rnd.Participants, func(p surveys.Participant) bool { return p.UserID == userID })
}

func status(rnd *surveys.Round, userID int64) string {
	switch {
	case !submitted(rnd, userID):
		return "new"
	case surveys.NeedsCheck(rnd, userID):
		return "check"
	}
	return "submitted"
}

// after: a is later than b; a missing time (a draft's) is the earliest.
func after(a, b db.NullTime) bool { return a.Valid && (!b.Valid || a.V.After(b.V.Time)) }

func (s *server) home(ctx context.Context, d *surveys.DB, viewer auth.Viewer) (HomeOut, error) {
	all, err := surveys.All(ctx, d)
	if err != nil {
		return HomeOut{}, err
	}
	out := HomeOut{ToAnswer: []ToAnswer{}, Mine: []Mine{}, Drafts: []DraftRow{}}
	var toAnswer, mine, drafts []*surveys.Survey
	for _, sv := range all {
		rnd := sv.CurrentRound()
		if !rnd.ClosedAt.Valid && isParticipant(rnd, viewer.ID) {
			toAnswer = append(toAnswer, sv)
		}
		if sv.AuthorID == viewer.ID {
			if sv.IsDraft() {
				drafts = append(drafts, sv)
			} else {
				mine = append(mine, sv)
			}
		}
	}
	// Stable sorts, newest first, as Python's sort(reverse=True): ties keep the order the database gave
	slices.SortStableFunc(toAnswer, func(a, b *surveys.Survey) int {
		return cmpDesc(a.CurrentRound().OpenedAt, b.CurrentRound().OpenedAt)
	})
	slices.SortStableFunc(drafts, func(a, b *surveys.Survey) int { return b.CreatedAt.Compare(a.CreatedAt.Time) })
	// Open ones first, then by the last time a round was opened
	slices.SortStableFunc(mine, func(a, b *surveys.Survey) int {
		ra, rb := a.CurrentRound(), b.CurrentRound()
		if openA, openB := !ra.ClosedAt.Valid, !rb.ClosedAt.Valid; openA != openB {
			if openA {
				return -1
			}
			return 1
		}
		return cmpDesc(ra.OpenedAt, rb.OpenedAt)
	})
	for _, sv := range toAnswer {
		rnd := sv.CurrentRound()
		out.ToAnswer = append(out.ToAnswer, ToAnswer{
			ID: sv.ID, Title: sv.Title, Author: person(sv.Author), Round: int(rnd.Number), Status: status(rnd, viewer.ID),
		})
	}
	for _, sv := range mine {
		rnd := sv.CurrentRound()
		out.Mine = append(out.Mine, Mine{
			ID: sv.ID, Title: sv.Title, Round: int(rnd.Number), Open: !rnd.ClosedAt.Valid,
			Submitted: len(rnd.Submissions), Total: total(rnd),
		})
	}
	for _, sv := range drafts {
		out.Drafts = append(out.Drafts, DraftRow{
			ID: sv.ID, Title: sv.Title, Kind: SurveyKind(sv.Kind), Size: len(sv.CurrentRound().Items),
		})
	}
	return out, nil
}

// cmpDesc orders later times first.
func cmpDesc(a, b db.NullTime) int {
	switch {
	case after(a, b):
		return -1
	case after(b, a):
		return 1
	}
	return 0
}

func sectionsOut(rnd *surveys.Round) []SectionOut {
	out := []SectionOut{}
	for _, sec := range rnd.Sections {
		out = append(out, SectionOut{Position: int(sec.Position), Title: sec.Title, Start: int(sec.Start)})
	}
	return out
}

func (s *server) view(ctx context.Context, d *surveys.DB, sv *surveys.Survey, viewer auth.Viewer) (SurveyView, error) {
	rnd := sv.CurrentRound()
	isAuthor := sv.AuthorID == viewer.ID
	var myAt db.NullTime
	for _, sub := range rnd.Submissions {
		if sub.UserID == viewer.ID {
			myAt = db.NullTime{V: sub.SubmittedAt, Valid: true}
		}
	}
	out := SurveyView{
		ID: sv.ID, Title: sv.Title, Kind: SurveyKind(sv.Kind), Question: nullString(sv.Question),
		Author: person(sv.Author), IsAuthor: isAuthor, IsParticipant: isParticipant(rnd, viewer.ID), Draft: sv.IsDraft(),
		Round: RoundView{
			Number: int(rnd.Number), OpenedAt: apiTime(rnd.OpenedAt), ClosedAt: apiTime(rnd.ClosedAt),
			Items: []RoundItemOut{}, Sections: sectionsOut(rnd),
		},
		MySubmitted: apiTime(myAt),
	}
	for _, ri := range rnd.Items {
		out.Round.Items = append(out.Round.Items, RoundItemOut{
			ItemID: ri.ItemID, Text: ri.Text, ChangedAt: apiTime(ri.ChangedAt), PreviousText: nullString(ri.PreviousText),
			PictureA: nullString(ri.PictureAID), PictureB: nullString(ri.PictureBID),
			LabelA: nullString(ri.LabelA), LabelB: nullString(ri.LabelB),
			ChangedSinceMySubmit: myAt.Valid && after(ri.ChangedAt, myAt),
		})
	}
	if myAt.Valid {
		out.MyAnswers = map[int64]AnswerValue{}
		for _, a := range rnd.Answers {
			if a.UserID == viewer.ID {
				out.MyAnswers[a.ItemID] = AnswerValue(a.Value)
			}
		}
	}
	if isAuthor {
		onlyHere, err := surveys.OnlyHerePictures(ctx, d, sv)
		if err != nil {
			return SurveyView{}, err
		}
		out.OnlyHerePictures = &onlyHere
		participants := slices.Clone(rnd.Participants)
		slices.SortStableFunc(participants, func(a, b surveys.Participant) int { return cmp.Compare(a.User.NameKey, b.User.NameKey) })
		out.Participants = []ParticipantOut{}
		for _, p := range participants {
			out.Participants = append(out.Participants, ParticipantOut{
				Person: person(p.User), Active: p.User.IsActive, Submitted: submitted(rnd, p.UserID),
				NeedsCheck: surveys.NeedsCheck(rnd, p.UserID),
			})
		}
		out.DefaultParticipants = []int64{}
		for _, u := range surveys.DefaultParticipants(sv) {
			out.DefaultParticipants = append(out.DefaultParticipants, u.ID)
		}
	}
	return out, nil
}

func (s *server) results(sv *surveys.Survey) ResultsOut {
	out := ResultsOut{Rounds: []RoundResult{}}
	for _, rnd := range sv.Rounds {
		order := map[int64]int64{}
		for _, ri := range rnd.Items {
			order[ri.ItemID] = ri.Position
		}
		answers := slices.Clone(rnd.Answers)
		slices.SortStableFunc(answers, func(a, b q.Answer) int {
			return cmp.Or(cmp.Compare(sv.User(a.UserID).NameKey, sv.User(b.UserID).NameKey), cmp.Compare(order[a.ItemID], order[b.ItemID]))
		})
		result := RoundResult{
			Number: int(rnd.Number), OpenedAt: Time{rnd.OpenedAt.V.Time}, ClosedAt: apiTime(rnd.ClosedAt),
			Submitted: len(rnd.Submissions), Total: total(rnd), Items: []ResultItem{}, Sections: sectionsOut(rnd),
			Answers: []ResultAnswer{},
		}
		for _, ri := range rnd.Items {
			result.Items = append(result.Items, ResultItem{
				ItemID: ri.ItemID, Text: ri.Text, PictureA: nullString(ri.PictureAID), PictureB: nullString(ri.PictureBID),
				LabelA: nullString(ri.LabelA), LabelB: nullString(ri.LabelB),
			})
		}
		for _, a := range answers {
			result.Answers = append(result.Answers, ResultAnswer{
				Person: person(sv.User(a.UserID)), ItemID: a.ItemID, Value: AnswerValue(a.Value),
				OldWording: surveys.OldWording(rnd, a.UserID, a.ItemID),
			})
		}
		out.Rounds = append(out.Rounds, result)
	}
	return out
}

func draftContent(in DraftIn) surveys.DraftContent {
	out := surveys.DraftContent{
		Kind: surveys.SurveyKind(in.Kind), Title: in.Title, Items: in.Items, Question: in.Question, Sections: sections(in.Sections),
	}
	for _, p := range in.Pairs {
		out.Pairs = append(out.Pairs, surveys.Pair{PictureA: p.PictureA, PictureB: p.PictureB, LabelA: p.LabelA, LabelB: p.LabelB})
	}
	return out
}

func itemTexts(given []AgainItemIn) []surveys.ItemText {
	out := make([]surveys.ItemText, 0, len(given))
	for _, i := range given {
		out = append(out, surveys.ItemText{ItemID: i.ItemID, Text: i.Text})
	}
	return out
}

// changed runs a change of the survey as its author, and answers the survey as it is afterwards.
func (s *server) changed(ctx context.Context, surveyID string, change func(d *surveys.DB, sv *surveys.Survey) error) (*viewOut, error) {
	viewer := auth.ViewerFrom(ctx)
	out := &viewOut{}
	err := s.inTx(ctx, func(d *surveys.DB) error {
		sv, err := visibility.LoadAsAuthor(ctx, d, surveyID, viewer)
		if err != nil {
			return err
		}
		if err := change(d, sv); err != nil {
			return err
		}
		if sv, err = surveys.Load(ctx, d, sv.ID); err != nil {
			return err
		}
		out.Body, err = s.view(ctx, d, sv, viewer)
		return err
	})
	return out, err
}

func (s *server) registerSurveys() {
	tags := []string{"surveys"}

	loggedIn(s, huma.Operation{OperationID: "home", Method: http.MethodGet, Path: "/api/home", Tags: tags, Summary: "Home"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body HomeOut }, error) {
			out := &struct{ Body HomeOut }{}
			err := s.inTx(ctx, func(d *surveys.DB) (err error) {
				out.Body, err = s.home(ctx, d, auth.ViewerFrom(ctx))
				return err
			})
			return out, err
		})

	loggedIn(s, huma.Operation{
		OperationID: "get_survey", Method: http.MethodGet, Path: "/api/surveys/{survey_id}", Tags: tags, Summary: "Get Survey",
	}, func(ctx context.Context, in *surveyPath) (*viewOut, error) {
		viewer := auth.ViewerFrom(ctx)
		out := &viewOut{}
		err := s.inTx(ctx, func(d *surveys.DB) error {
			access, err := visibility.LoadFor(ctx, d, in.SurveyID, viewer)
			if err != nil {
				return err
			}
			out.Body, err = s.view(ctx, d, access.Survey, viewer)
			return err
		})
		return out, err
	})

	loggedIn(s, huma.Operation{
		OperationID: "create", Method: http.MethodPost, Path: "/api/surveys", Tags: tags, Summary: "Create",
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *struct{ Body SurveyIn }) (*struct{ Body CreatedOut }, error) {
		viewer := auth.ViewerFrom(ctx)
		out := &struct{ Body CreatedOut }{}
		err := s.inTx(ctx, func(d *surveys.DB) error {
			sv, err := surveys.Create(ctx, d, viewer.User, in.Body.Title, in.Body.Items, in.Body.Participants, surveys.Options{
				Kind: surveys.SurveyKind(in.Body.Kind), Question: in.Body.Question, Pairs: pairs(in.Body.Pairs),
				Sections: sections(in.Body.Sections),
			})
			if err != nil {
				return err
			}
			out.Body.ID = sv.ID
			return nil
		})
		return out, err
	})

	loggedIn(s, huma.Operation{
		OperationID: "new_draft", Method: http.MethodPost, Path: "/api/drafts", Tags: tags, Summary: "New Draft",
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *struct{ Body DraftIn }) (*struct{ Body CreatedOut }, error) {
		viewer := auth.ViewerFrom(ctx)
		out := &struct{ Body CreatedOut }{}
		err := s.inTx(ctx, func(d *surveys.DB) error {
			sv, err := surveys.SaveDraft(ctx, d, viewer.User, nil, draftContent(in.Body))
			if err != nil {
				return err
			}
			out.Body.ID = sv.ID
			return nil
		})
		return out, err
	})

	loggedIn(s, huma.Operation{
		OperationID: "save_draft", Method: http.MethodPut, Path: "/api/drafts/{survey_id}", Tags: tags, Summary: "Save Draft",
	}, func(ctx context.Context, in *struct {
		SurveyID string `path:"survey_id"`
		Body     DraftIn
	}) (*viewOut, error) {
		viewer := auth.ViewerFrom(ctx)
		return s.changed(ctx, in.SurveyID, func(d *surveys.DB, sv *surveys.Survey) error {
			_, err := surveys.SaveDraft(ctx, d, viewer.User, sv, draftContent(in.Body))
			return err
		})
	})

	loggedIn(s, huma.Operation{
		OperationID: "send_draft", Method: http.MethodPost, Path: "/api/drafts/{survey_id}/send", Tags: tags,
		Summary: "Send Draft",
	}, func(ctx context.Context, in *struct {
		SurveyID string `path:"survey_id"`
		Body     SendIn
	}) (*viewOut, error) {
		return s.changed(ctx, in.SurveyID, func(d *surveys.DB, sv *surveys.Survey) error {
			_, err := surveys.SendDraft(ctx, d, sv, in.Body.Participants)
			return err
		})
	})

	loggedIn(s, huma.Operation{
		OperationID: "edit_round", Method: http.MethodPatch, Path: "/api/surveys/{survey_id}/round", Tags: tags,
		Summary: "Edit Round",
	}, func(ctx context.Context, in *struct {
		SurveyID string `path:"survey_id"`
		Body     RoundEditIn
	}) (*viewOut, error) {
		edit := surveys.Edit{
			Title: in.Body.Title, Add: in.Body.Add, Remove: in.Body.Remove, Question: in.Body.Question,
		}
		if in.Body.Items != nil {
			edit.Items = []surveys.ItemText{}
			for _, i := range in.Body.Items {
				edit.Items = append(edit.Items, surveys.ItemText{ItemID: &i.ItemID, Text: i.Text})
			}
		}
		if in.Body.Sections != nil {
			edit.Sections = []surveys.SectionTitle{}
			for _, t := range in.Body.Sections {
				edit.Sections = append(edit.Sections, surveys.SectionTitle{Position: int64(t.Position), Title: t.Title})
			}
		}
		for _, l := range in.Body.Labels {
			edit.Labels = append(edit.Labels, surveys.PairLabels{ItemID: l.ItemID, LabelA: l.LabelA, LabelB: l.LabelB})
		}
		return s.changed(ctx, in.SurveyID, func(d *surveys.DB, sv *surveys.Survey) error {
			_, err := surveys.EditOpenRound(ctx, d, sv, edit)
			return err
		})
	})

	loggedIn(s, huma.Operation{
		OperationID: "close", Method: http.MethodPost, Path: "/api/surveys/{survey_id}/round/close", Tags: tags,
		Summary: "Close",
	}, func(ctx context.Context, in *surveyPath) (*viewOut, error) {
		return s.changed(ctx, in.SurveyID, func(d *surveys.DB, sv *surveys.Survey) error {
			_, err := surveys.Close(ctx, d, sv)
			return err
		})
	})

	loggedIn(s, huma.Operation{
		OperationID: "again", Method: http.MethodPost, Path: "/api/surveys/{survey_id}/rounds", Tags: tags, Summary: "Again",
	}, func(ctx context.Context, in *struct {
		SurveyID string `path:"survey_id"`
		Body     AgainIn
	}) (*viewOut, error) {
		return s.changed(ctx, in.SurveyID, func(d *surveys.DB, sv *surveys.Survey) error {
			_, err := surveys.SendAgain(ctx, d, sv, in.Body.Title, itemTexts(in.Body.Items), in.Body.Participants,
				surveys.Options{Question: in.Body.Question, Pairs: pairs(in.Body.Pairs), Sections: sections(in.Body.Sections)})
			return err
		})
	})

	loggedIn(s, huma.Operation{
		OperationID: "answer", Method: http.MethodPut, Path: "/api/surveys/{survey_id}/answers", Tags: tags, Summary: "Answer",
	}, func(ctx context.Context, in *struct {
		SurveyID string `path:"survey_id"`
		Body     AnswersIn
	}) (*viewOut, error) {
		viewer := auth.ViewerFrom(ctx)
		out := &viewOut{}
		err := s.inTx(ctx, func(d *surveys.DB) error {
			access, err := visibility.LoadFor(ctx, d, in.SurveyID, viewer)
			if err != nil {
				return err
			}
			given := map[int64]surveys.AnswerValue{}
			seen := surveys.Seen{Round: new(int64(in.Body.Round)), ChangedAt: map[int64]*time.Time{}}
			for _, a := range in.Body.Answers {
				given[a.ItemID] = surveys.AnswerValue(a.Value)
				seen.ChangedAt[a.ItemID] = nil
				if a.ChangedAt != nil {
					seen.ChangedAt[a.ItemID] = &a.ChangedAt.Time
				}
			}
			if len(given) != len(in.Body.Answers) {
				// The same entry twice: not a complete set of answers
				return apierr.New(http.StatusConflict, "answers_incomplete", nil)
			}
			if _, err := surveys.Submit(ctx, d, access.Survey, viewer.User, given, seen); err != nil {
				return err
			}
			sv, err := surveys.Load(ctx, d, access.Survey.ID)
			if err != nil {
				return err
			}
			out.Body, err = s.view(ctx, d, sv, viewer)
			return err
		})
		return out, err
	})

	loggedIn(s, huma.Operation{
		OperationID: "delete", Method: http.MethodDelete, Path: "/api/surveys/{survey_id}", Tags: tags, Summary: "Delete",
		Description:   "pictures=delete: also the survey's pictures that no other survey uses; without it they all stay.",
		DefaultStatus: http.StatusNoContent,
		// Read as FastAPI reads it (literalQuery), not by Huma
		Parameters: []*huma.Param{queryParam("pictures", &huma.Schema{Type: "string", Enum: []any{"delete"}, Nullable: true}, "")},
	}, func(ctx context.Context, in *surveyPath) (*struct{}, error) {
		withPictures, err := literalQuery(request(ctx), "pictures", "delete")
		if err != nil {
			return nil, err
		}
		viewer := auth.ViewerFrom(ctx)
		return nil, s.inTx(ctx, func(d *surveys.DB) error {
			sv, err := visibility.LoadAsAuthor(ctx, d, in.SurveyID, viewer)
			if err != nil {
				return err
			}
			return surveys.Delete(ctx, d, sv, withPictures)
		})
	})

	loggedIn(s, huma.Operation{
		OperationID: "results", Method: http.MethodGet, Path: "/api/surveys/{survey_id}/results", Tags: tags,
		Summary: "Results",
	}, func(ctx context.Context, in *surveyPath) (*struct{ Body ResultsOut }, error) {
		viewer := auth.ViewerFrom(ctx)
		out := &struct{ Body ResultsOut }{}
		err := s.inTx(ctx, func(d *surveys.DB) error {
			sv, err := visibility.LoadAsAuthor(ctx, d, in.SurveyID, viewer)
			if err != nil {
				return err
			}
			if sv.IsDraft() {
				return apierr.New(http.StatusConflict, "not_sent_yet", nil)
			}
			out.Body = s.results(sv)
			return nil
		})
		return out, err
	})
}
