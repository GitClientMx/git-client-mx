import { ApplicationConfig, provideBrowserGlobalErrorListeners } from '@angular/core';
import { provideRouter, withComponentInputBinding, withHashLocation } from '@angular/router';

import { routes } from './app.routes';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    // Hash-URL's: bij een herlaad in de webview vraagt de assetserver dan altijd index.html op,
    // en niet een pad als /history dat in de gebouwde app niet bestaat.
    // Inputs uit route-data, zodat een pagina zijn kop en mijlpaal als input krijgt.
    provideRouter(routes, withHashLocation(), withComponentInputBinding()),
  ],
};
