import axios from 'axios';
import api from './api';
import type { Schemas } from './apiTypes';

export type HomeOut = Schemas['HomeOut'];
export type SurveyView = Schemas['SurveyView'];
export type SurveyIn = Schemas['SurveyIn'];
export type DraftIn = Schemas['DraftIn'];
export type RoundItemOut = Schemas['RoundItemOut'];
export type RoundEditIn = Schemas['RoundEditIn'];
export type AgainIn = Schemas['AgainIn'];
export type AnswerValue = Schemas['AnswerValue'];
export type ResultsOut = Schemas['ResultsOut'];
export type PersonOut = Schemas['PersonOut'];

export const getHome = async () => (await api.get<HomeOut>('/api/home')).data;
export const getSurvey = async (id: string) => (await api.get<SurveyView>(`/api/surveys/${id}`)).data;
// The new survey's id, to go to its results
export const createSurvey = async (body: SurveyIn) => (await api.post<Schemas['CreatedOut']>('/api/surveys', body)).data.id;
// A new draft: its id
export const createDraft = async (body: DraftIn) => (await api.post<Schemas['CreatedOut']>('/api/drafts', body)).data.id;
export const saveDraft = async (id: string, body: DraftIn) => (await api.put<SurveyView>(`/api/drafts/${id}`, body)).data;
// Round 1 opens for these people
export const sendDraft = async (id: string, participants: number[]) =>
    (await api.post<SurveyView>(`/api/drafts/${id}/send`, { participants })).data;
export const editRound = async (id: string, body: RoundEditIn) =>
    (await api.patch<SurveyView>(`/api/surveys/${id}/round`, body)).data;
export const closeRound = async (id: string) => (await api.post<SurveyView>(`/api/surveys/${id}/round/close`)).data;
export const sendAgain = async (id: string, body: AgainIn) =>
    (await api.post<SurveyView>(`/api/surveys/${id}/rounds`, body)).data;
// With deletePictures the survey's pictures that no other survey uses go too; otherwise all pictures stay
export const deleteSurvey = async (id: string, deletePictures = false) => {
    await api.delete(`/api/surveys/${id}`, { params: deletePictures ? { pictures: 'delete' } : undefined });
};
export const getResults = async (id: string) => (await api.get<ResultsOut>(`/api/surveys/${id}/results`)).data;
export const getPeople = async () => (await api.get<PersonOut[]>('/api/users')).data;

// The pages hold answers by item id; the backend wants a list. `view` is the survey as the page showed it: its round
// and each entry's changed_at tell the backend which wording the person answered, so a stale page is refused.
export const submitAnswers = async (id: string, view: SurveyView, answers: Record<number, AnswerValue>) => {
    const changedAt = new Map(view.round.items.map((item) => [item.item_id, item.changed_at]));
    return (
        await api.put<SurveyView>(`/api/surveys/${id}/answers`, {
            round: view.round.number,
            answers: Object.entries(answers).map(([item_id, value]) => ({
                item_id: Number(item_id),
                value,
                changed_at: changedAt.get(Number(item_id)) ?? null,
            })),
        })
    ).data;
};

// The code of a backend error, whether it came alone ({detail: "x"}) or with values ({detail: {code: "x"}})
export function errorCode(e: unknown): string | null {
    const detail = axios.isAxiosError(e) ? e.response?.data?.detail : undefined;
    if (typeof detail === 'string') return detail;
    return typeof detail?.code === 'string' ? detail.code : null;
}
