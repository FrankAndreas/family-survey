import type de from './de';

// Same keys as de.ts: a missing or extra key is a type error
const en: typeof de = {
    common: {
        appName: 'Surveys',
        loading: 'Loading…',
    },
    nav: {
        hub: '⌂ Hub',
        logout: 'Log out',
        skipToContent: 'Skip to content',
    },
    roles: { PARENT: 'Parent', CHILD: 'Child' },
    access: {
        noAccessTitle: 'No access',
        noAccess: 'Please ask a parent to give you access to the surveys in the family hub.',
        otherPerson: 'Log in as someone else',
        hubDownTitle: 'Logging in does not work right now',
        hubDown: 'The family hub or the surveys are not answering (maybe the NAS is restarting).',
        retry: 'Try again',
    },
    home: {
        toAnswer: 'Open for you',
        mine: 'My surveys',
        from: 'from {{name}}',
        status: { new: 'new', submitted: 'submitted', check: 'changed, please check' },
        round: 'Round {{round}}',
        roundProgress: 'Round {{round}} · {{submitted}} of {{total}}',
        open: 'open',
        closed: 'closed',
        newSurvey: 'New survey',
        emptyTitle: 'No surveys yet',
        empty: 'Start a survey and the family answers with yes, maybe or no.',
    },
    answer: {
        from: 'from {{name}}',
        yes: 'Yes',
        maybe: 'Maybe',
        no: 'No',
        submit: 'Submit',
        sending: 'Sending…',
        incomplete: 'Answer every item, then you can submit.',
        submitted: 'Submitted. You can change your answers until {{name}} closes the survey.',
        changed: 'Changed, before: «{{previous}}»',
        closedTitle: 'Closed in the meantime',
        closed: 'This survey is closed, answers are no longer possible.',
        gone: 'This survey no longer exists',
        results: 'View results',
        backHome: 'To the surveys',
        leave: 'You have answers that are not submitted yet. Leave anyway?',
    },
    errors: {
        generic: 'Something went wrong. Please try again.',
        network: 'The server cannot be reached.',
        not_logged_in: 'You are no longer logged in.',
        no_access: 'You have no access to the surveys. A parent can give it in the family hub.',
        hub_unavailable: 'The family hub cannot be reached right now. Try again in a moment.',
        csrf: 'This change did not come from the surveys themselves. Reload the page.',
    },
};

export default en;
