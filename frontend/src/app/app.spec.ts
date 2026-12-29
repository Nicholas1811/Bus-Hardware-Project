import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { App } from './app';
import { BusStop } from './bus-stops';
import { passwordInterceptor } from './password';

const HOTEL: BusStop = {
  BusStopCode: '01012',
  RoadName: 'Victoria St',
  Description: 'Hotel Grand Pacific',
};
const BLOCK: BusStop = { BusStopCode: '83139', RoadName: 'Still Rd', Description: 'Opp Blk 1' };

describe('App', () => {
  let fixture: ComponentFixture<App>;
  let http: HttpTestingController;

  beforeEach(() => {
    vi.useFakeTimers();
    localStorage.clear();
    TestBed.configureTestingModule({
      imports: [App],
      providers: [
        provideHttpClient(withInterceptors([passwordInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(App);
    fixture.detectChanges();
  });

  afterEach(() => {
    vi.useRealTimers();
    http.verify();
  });

  const element = () => fixture.nativeElement as HTMLElement;
  const text = () => element().textContent;

  function type(selector: string, value: string): void {
    const input = element().querySelector<HTMLInputElement>(selector)!;
    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  function search(query: string): void {
    type('input[type=search]', query);
    vi.advanceTimersByTime(250);
  }

  function showCurrent(stop: BusStop): void {
    http.expectOne('/api/selection').flush(stop);
    fixture.detectChanges();
  }

  function refuse(): void {
    http
      .expectOne('/api/selection')
      .flush('password required', { status: 401, statusText: 'Unauthorized' });
    fixture.detectChanges();
  }

  it('shows the selected stop', () => {
    showCurrent(HOTEL);
    expect(text()).toContain('01012');
    expect(text()).toContain('Hotel Grand Pacific');
  });

  it('says so when no stop has been selected', () => {
    http
      .expectOne('/api/selection')
      .flush('no bus stop selected', { status: 400, statusText: 'Bad Request' });
    fixture.detectChanges();
    expect(text()).toContain('No stop chosen yet');
  });

  it('sends one search after typing stops', () => {
    showCurrent(HOTEL);
    type('input[type=search]', 'sti');
    vi.advanceTimersByTime(100);
    search('still');

    http.expectOne('/api/query?Query=still').flush([BLOCK]);
    fixture.detectChanges();
    expect(element().querySelectorAll('.results button').length).toBe(1);
  });

  it('does not search for a single character', () => {
    showCurrent(HOTEL);
    search('s');
    http.expectNone('/api/query?Query=s');
  });

  it('cancels a search when a newer one starts', () => {
    showCurrent(HOTEL);
    search('hotel');
    const older = http.expectOne('/api/query?Query=hotel');
    search('still');
    expect(older.cancelled).toBe(true);
    http.expectOne('/api/query?Query=still').flush([BLOCK]);
  });

  it('keeps searching after a search fails', () => {
    showCurrent(HOTEL);
    search('hotel');
    http.expectOne('/api/query?Query=hotel').flush('', { status: 502, statusText: 'Bad Gateway' });
    fixture.detectChanges();
    expect(text()).toContain('The search did not work');

    search('still');
    http.expectOne('/api/query?Query=still').flush([BLOCK]);
  });

  it('posts the code of the clicked stop and shows it', () => {
    showCurrent(HOTEL);
    search('still');
    http.expectOne('/api/query?Query=still').flush([BLOCK]);
    fixture.detectChanges();

    element().querySelector<HTMLButtonElement>('.results button')!.click();

    const post = http.expectOne({ method: 'POST', url: '/api/selection' });
    expect(post.request.body.toString()).toBe('BusCode=83139');
    post.flush(BLOCK);
    fixture.detectChanges();
    expect(element().querySelector('.sign')!.textContent).toContain('83139');
  });

  it('keeps the old stop when saving fails', () => {
    showCurrent(HOTEL);
    search('still');
    http.expectOne('/api/query?Query=still').flush([BLOCK]);
    fixture.detectChanges();
    element().querySelector<HTMLButtonElement>('.results button')!.click();

    http
      .expectOne({ method: 'POST', url: '/api/selection' })
      .flush('', { status: 502, statusText: 'Bad Gateway' });
    fixture.detectChanges();
    expect(element().querySelector('.sign')!.textContent).toContain('01012');
  });

  it('asks for the password, rejects a wrong one and remembers the right one', () => {
    refuse();
    expect(element().querySelector('input[type=password]')).not.toBeNull();
    expect(text()).not.toContain('not right');

    type('input[type=password]', 'wrong');
    element().querySelector<HTMLButtonElement>('.unlock button')!.click();
    refuse();
    expect(text()).toContain('That password is not right.');
    expect(localStorage.getItem('password')).toBeNull();

    type('input[type=password]', 'right');
    element().querySelector<HTMLButtonElement>('.unlock button')!.click();
    const request = http.expectOne('/api/selection');
    expect(request.request.headers.get('X-App-Password')).toBe('right');
    request.flush(HOTEL);
    fixture.detectChanges();
    expect(text()).toContain('Hotel Grand Pacific');
    expect(localStorage.getItem('password')).toBe('right');
  });
});
