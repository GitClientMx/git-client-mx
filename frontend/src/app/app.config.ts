import { registerLocaleData } from '@angular/common';
import localeEnGb from '@angular/common/locales/en-GB';
import { ApplicationConfig, LOCALE_ID, provideBrowserGlobalErrorListeners } from '@angular/core';
import { provideRouter, TitleStrategy, withComponentInputBinding, withHashLocation } from '@angular/router';

import { routes } from './app.routes';
import { RepositoryTitleStrategy } from './core/state/repository-title-strategy';

// Datums en getallen in Brits Engels: dag voor maand en een 24-uursklok.
registerLocaleData(localeEnGb);

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    { provide: LOCALE_ID, useValue: 'en-GB' },
    // Hash-URL's: bij een herlaad in de webview vraagt de assetserver dan altijd index.html op,
    // en niet een pad als /history dat in de gebouwde app niet bestaat. Inputs uit route-data,
    // zodat een pagina zijn kop en mijlpaal als input krijgt.
    provideRouter(routes, withHashLocation(), withComponentInputBinding()),
    { provide: TitleStrategy, useExisting: RepositoryTitleStrategy },
  ],
};
