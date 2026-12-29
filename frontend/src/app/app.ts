import { HttpErrorResponse } from '@angular/common/http';
import { Component, inject, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatListModule } from '@angular/material/list';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { MatSnackBar } from '@angular/material/snack-bar';
import {
  catchError,
  debounceTime,
  distinctUntilChanged,
  map,
  of,
  startWith,
  switchMap,
} from 'rxjs';

import { BusStop, BusStops, MAX_RESULTS } from './bus-stops';
import { PasswordStore } from './password';

type Search =
  { state: 'idle' | 'loading' | 'failed' } | { state: 'done'; query: string; stops: BusStop[] };

const MIN_QUERY_LENGTH = 2;

@Component({
  imports: [
    MatButtonModule,
    MatFormFieldModule,
    MatInputModule,
    MatListModule,
    MatProgressBarModule,
    ReactiveFormsModule,
  ],
  selector: 'app-root',
  styleUrl: './app.scss',
  templateUrl: './app.html',
})
export class App {
  private readonly busStops = inject(BusStops);
  private readonly passwords = inject(PasswordStore);
  private readonly snackBar = inject(MatSnackBar);

  protected readonly maxResults = MAX_RESULTS;
  protected readonly passwordNeeded = this.passwords.needed.asReadonly();
  protected readonly password = new FormControl('', { nonNullable: true });
  protected readonly unlockError = signal('');

  protected readonly current = signal<BusStop | null>(null);
  protected readonly currentState = signal<'loading' | 'ready' | 'failed'>('loading');
  protected readonly savingCode = signal<string | null>(null);

  protected readonly query = new FormControl('', { nonNullable: true });
  protected readonly search = toSignal(
    this.query.valueChanges.pipe(
      map((query) => query.trim()),
      debounceTime(250),
      distinctUntilChanged(),
      // switchMap drops the previous search, so a slow old reply cannot replace a newer one.
      switchMap((query) => this.runSearch(query)),
    ),
    { initialValue: { state: 'idle' } as Search },
  );

  constructor() {
    this.loadCurrent();
  }

  protected loadCurrent(): void {
    this.currentState.set('loading');
    this.busStops.selected().subscribe({
      next: (stop) => {
        this.current.set(stop);
        this.currentState.set('ready');
        this.passwords.needed.set(false);
        this.unlockError.set('');
        this.password.reset();
      },
      error: (error: HttpErrorResponse) => {
        this.currentState.set('failed');
        // The first refusal only means a password is needed, so nothing was typed wrongly.
        if (!this.password.value) return;
        this.unlockError.set(
          error.status === 401
            ? 'That password is not right.'
            : 'Cannot reach the server. Try again.',
        );
      },
    });
  }

  protected unlock(event: Event): void {
    event.preventDefault();
    if (!this.password.value) return;
    this.passwords.set(this.password.value);
    this.loadCurrent();
  }

  protected select(stop: BusStop): void {
    if (this.savingCode()) return;
    this.savingCode.set(stop.BusStopCode);
    this.busStops.select(stop.BusStopCode).subscribe({
      next: (saved) => {
        this.savingCode.set(null);
        this.current.set(saved);
        this.currentState.set('ready');
        this.snackBar.open(`Display changed to ${saved.Description}`, undefined, {
          duration: 3000,
        });
      },
      error: () => {
        this.savingCode.set(null);
        this.snackBar.open('The stop was not changed. Try again.', 'OK', { duration: 6000 });
      },
    });
  }

  private runSearch(query: string) {
    if (query.length < MIN_QUERY_LENGTH) return of<Search>({ state: 'idle' });
    return this.busStops.search(query).pipe(
      map((stops): Search => ({ state: 'done', query, stops })),
      startWith<Search>({ state: 'loading' }),
      catchError(() => of<Search>({ state: 'failed' })),
    );
  }
}
