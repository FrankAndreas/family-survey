import axios from 'axios';
import api, { errorMessage, errorStatus } from './api';
import i18n from './i18n';
import type { Schemas } from './apiTypes';

export type PictureOut = Schemas['PictureOut'];
export type PictureLimits = Schemas['PictureLimits'];
export type CategoriesOut = Schemas['CategoriesOut'];
export type PictureUsage = Schemas['PictureUsageOut'];

export const uploadPicture = async (file: File | Blob, label?: string): Promise<PictureOut> => {
    const form = new FormData();
    form.append('file', file, file instanceof File ? file.name : 'image');
    // Without a label the backend uses the file name; a pasted image or a blob has none, so it says so with ''
    if (label !== undefined) form.append('label', label);
    return (await api.post<PictureOut>('/api/pictures', form)).data;
};
export const pictureFromLink = async (url: string): Promise<PictureOut> =>
    (await api.post<PictureOut>('/api/pictures/from-link', { url })).data;
export const listPictures = async (filter: { category?: string; q?: string }): Promise<PictureOut[]> =>
    (await api.get<PictureOut[]>('/api/pictures', { params: filter })).data;
export const pictureCategories = async (): Promise<CategoriesOut> => (await api.get<CategoriesOut>('/api/pictures/categories')).data;
export const patchPicture = async (id: string, body: { label?: string; category?: string }): Promise<PictureOut> =>
    (await api.patch<PictureOut>(`/api/pictures/${id}`, body)).data;
export const deletePicture = async (id: string): Promise<void> => {
    await api.delete(`/api/pictures/${id}`);
};
export const pictureUsage = async (): Promise<PictureUsage> => (await api.get<PictureUsage>('/api/pictures/usage')).data;
export const pictureUrl = (id: string, size?: 'thumb'): string => `/api/pictures/${id}${size ? `?size=${size}` : ''}`;

// The limits the pages check with, from /api/config: the backend keeps them in one place (limits.py)
let loading: Promise<PictureLimits> | null = null;

// Once per page load; a failed load is forgotten, so a retry asks again
export function loadPictureLimits(): Promise<PictureLimits> {
    if (!loading) {
        loading = api.get<Schemas['ConfigOut']>('/api/config').then(({ data }) => data.picture_limits);
        loading.catch(() => {
            loading = null;
        });
    }
    return loading;
}

// Whole megabytes (one decimal below 10), for the size text
export const megabytes = (bytes: number): number => Math.round((bytes / (1024 * 1024)) * 10) / 10;

// The text for a failed picture request. A picture past the limit is 413: from the backend with its code (the size in
// bytes), from nginx as an HTML page; both say the size in MB, as the limit is known here
export function pictureError(error: unknown, limits: PictureLimits): string {
    const detail = axios.isAxiosError(error) ? error.response?.data?.detail : undefined;
    const code = typeof detail === 'string' ? detail : detail?.code;
    if (code === 'picture_too_big' || (errorStatus(error) === 413 && code === undefined))
        return i18n.t('errors.picture_too_big', { max: megabytes(limits.max_upload_bytes) });
    return errorMessage(error);
}

// "9.4 MB", or "512 KB" below 1 MB ("0 KB" for nothing, at least "1 KB" for a few bytes)
export function sizeText(bytes: number): string {
    const kb = Math.round(bytes / 1024);
    // From 1023.5 KB on, the KB would round to 1024: that is 1 MB
    if (kb < 1024) return i18n.t('pictures.sizeKb', { size: bytes > 0 ? Math.max(1, kb) : 0 });
    const mb = bytes / (1024 * 1024);
    return i18n.t('pictures.sizeMb', { size: mb.toLocaleString(i18n.language, { maximumFractionDigits: 1 }) });
}
