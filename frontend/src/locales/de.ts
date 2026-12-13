// German texts (Swiss spelling: ss, never ß; informal du). en.ts must have the same keys (tsc checks it).
const de = {
    common: {
        appName: 'Umfragen',
        loading: 'Laden…',
    },
    nav: {
        hub: '⌂ Hub',
        logout: 'Abmelden',
        skipToContent: 'Zum Inhalt springen',
    },
    roles: { PARENT: 'Elternteil', CHILD: 'Kind' },
    access: {
        noAccessTitle: 'Kein Zugang',
        noAccess: 'Bitte einen Elternteil, dir im Familien-Hub Zugang zu den Umfragen zu geben.',
        otherPerson: 'Als jemand anderes anmelden',
        hubDownTitle: 'Anmelden geht gerade nicht',
        hubDown: 'Der Familien-Hub oder die Umfragen antworten gerade nicht (vielleicht startet das NAS neu).',
        retry: 'Nochmals versuchen',
    },
    home: {
        toAnswer: 'Für dich offen',
        mine: 'Meine Umfragen',
        from: 'von {{name}}',
        status: { new: 'neu', submitted: 'abgeschickt', check: 'geändert, bitte prüfen' },
        round: 'Runde {{round}}',
        roundProgress: 'Runde {{round}} · {{submitted}} von {{total}}',
        open: 'offen',
        closed: 'geschlossen',
        newSurvey: 'Neue Umfrage',
        emptyTitle: 'Noch keine Umfragen',
        empty: 'Starte eine Umfrage, und die Familie antwortet mit Ja, Vielleicht oder Nein.',
    },
    errors: {
        generic: 'Etwas ist schiefgelaufen. Bitte versuche es nochmals.',
        network: 'Der Server ist nicht erreichbar.',
        not_logged_in: 'Du bist nicht mehr angemeldet.',
        no_access: 'Du hast keinen Zugang zu den Umfragen. Ein Elternteil kann ihn im Familien-Hub geben.',
        hub_unavailable: 'Der Familien-Hub ist gerade nicht erreichbar. Versuche es gleich nochmals.',
        csrf: 'Diese Änderung kam nicht von den Umfragen selbst. Lade die Seite neu.',
    },
};

export default de;
