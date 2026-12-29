import { HttpClient, HttpErrorResponse, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { catchError, Observable, of, throwError } from 'rxjs';

/** Field names match the JSON sent by the Go API. */
export interface BusStop {
  BusStopCode: string;
  RoadName: string;
  Description: string;
}

/** The most stops the API returns for one search. */
export const MAX_RESULTS = 20;

@Injectable({ providedIn: 'root' })
export class BusStops {
  private readonly http = inject(HttpClient);

  search(query: string): Observable<BusStop[]> {
    return this.http.get<BusStop[]>('/api/query', { params: { Query: query } });
  }

  /** The selected stop, or null if none has been selected yet. */
  selected(): Observable<BusStop | null> {
    return this.http
      .get<BusStop>('/api/selection')
      .pipe(
        catchError((error: HttpErrorResponse) =>
          error.status === 400 ? of(null) : throwError(() => error),
        ),
      );
  }

  select(code: string): Observable<BusStop> {
    // HttpParams as the body sends a form, which is what the Go handler reads.
    return this.http.post<BusStop>(
      '/api/selection',
      new HttpParams({ fromObject: { BusCode: code } }),
    );
  }
}
