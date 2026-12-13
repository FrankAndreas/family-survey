import type { PersonOut } from './surveys';

export const family: PersonOut[] = [
    { id: 1, name: 'Admin', color: '#64748b' },
    { id: 2, name: 'Lena', color: '#e11d48' },
    { id: 3, name: 'Tim', color: '#2563eb' },
];

export const fenced = (json: string) => `Gerne! Hier ist die Umfrage:\n\n\`\`\`json\n${json}\n\`\`\`\n\nViel Spass beim Planen.`;
export const ferien = '{"title":"Ferien","items":["Meer","Berge"],"participants":["  lena ","Oma"]}';
export const twice = '{"title":"Ferien","items":["Meer","Meer"]}';
