import { TestBed } from '@angular/core/testing';

import { Toast, ToastKind, ToastStore } from '../core/state/toast-store';
import { AppError, ErrorCode } from '../core/wails/app-error';
import { describeError } from '../core/wails/error-messages';

/** De fout-toasts die nu staan, de oudste eerst. */
export function errorToasts(): Toast[] {

  return toastsOf('error');
}

/** De succes-toasts die nu staan, de oudste eerst. */
export function successToasts(): Toast[] {

  return toastsOf('success');
}

/** De laatste fout-toast, of `undefined` als er geen staat. */
export function lastErrorToast(): Toast | undefined {

  return errorToasts().at(-1);
}

/** Alles wat de laatste fout-toast zegt (titel, melding en detail), of een lege tekst als er geen staat. */
export function lastErrorText(): string {

  return textOf(lastErrorToast());
}

/** Alles wat de laatste succes-toast zegt, of een lege tekst als er geen staat. */
export function lastSuccessText(): string {

  return textOf(successToasts().at(-1));
}

/** Alles wat de laatste toast van deze soort zegt, of een lege tekst als er geen staat; voor wat een pagina vasthoudt. */
export function lastToastText(kind: ToastKind): string {

  return textOf(toastsOf(kind).at(-1));
}

/** De melding die een toast toont bij een fout van de backend met deze code. */
export function messageOf(code: ErrorCode): string {

  return describeError(new AppError(code, ''));
}

function toastsOf(kind: ToastKind): Toast[] {

  return TestBed.inject(ToastStore).toasts().filter((toast) => toast.kind === kind);
}

function textOf(toast: Toast | undefined): string {

  return toast === undefined ? '' : [toast.title ?? '', toast.message, toast.detail].join(' ');
}
