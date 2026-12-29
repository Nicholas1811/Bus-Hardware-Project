import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { inject, Injectable, signal } from '@angular/core';
import { tap } from 'rxjs';

const STORAGE_KEY = 'password';

/** Remembers the password in this browser, and whether the server is asking for one. */
@Injectable({ providedIn: 'root' })
export class PasswordStore {
  readonly needed = signal(false);

  get(): string | null {
    return localStorage.getItem(STORAGE_KEY);
  }

  set(password: string): void {
    localStorage.setItem(STORAGE_KEY, password);
  }

  reject(): void {
    localStorage.removeItem(STORAGE_KEY);
    this.needed.set(true);
  }
}

/** Runs on every request: adds the password, and notices when the server refuses it. */
export const passwordInterceptor: HttpInterceptorFn = (request, next) => {
  const store = inject(PasswordStore);
  const password = store.get();
  const outgoing = password
    ? request.clone({ setHeaders: { 'X-App-Password': password } })
    : request;

  return next(outgoing).pipe(
    tap({
      error: (error: HttpErrorResponse) => {
        if (error.status === 401) store.reject();
      },
    }),
  );
};
