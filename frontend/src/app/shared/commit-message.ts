/** Lengte waarboven een onderwerpregel in `git log --oneline` en op GitHub wordt afgekapt. */
export const SUMMARY_SOFT_LIMIT = 50;
/** Lengte waarboven een onderwerpregel echt te lang is. */
export const SUMMARY_HARD_LIMIT = 72;

/**
 * Maakt een commitbericht van een onderwerpregel en een optionele toelichting, met de lege
 * regel ertussen die git verwacht.
 */
export function composeMessage(summary: string, description: string): string {

  const subject = summary.trim();
  const body = description.trim();

  return body === '' ? subject : `${subject}\n\n${body}`;
}

/**
 * Splitst een commitbericht in onderwerpregel en toelichting: het omgekeerde van composeMessage.
 */
export function splitMessage(message: string): { summary: string; description: string } {

  const [summary, ...rest] = message.replace(/\r\n/g, '\n').split('\n');

  return { summary: summary.trim(), description: rest.join('\n').trim() };
}
