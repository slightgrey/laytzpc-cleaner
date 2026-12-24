export interface Page<T> {
  rows: T[];
  total: number;
}

/**
 * Loads a long list one page at a time and remembers what was loaded. When the
 * list changes, make a new instance: late answers to the old one are ignored
 * because they only update the old instance.
 */
export class PagedList<T, P extends Page<T> = Page<T>> {
  first: P | null = null;
  error: unknown = null;
  private pages = new Map<number, T[]>();
  private loading = new Set<number>();
  private closed = false;

  constructor(
    private load: (offset: number, limit: number) => Promise<P>,
    private changed: () => void,
    readonly pageSize = 200,
    private keep = 20,
  ) {}

  get total(): number {
    return this.first?.total ?? 0;
  }

  row(index: number): T | undefined {
    return this.pages.get(Math.floor(index / this.pageSize))?.[index % this.pageSize];
  }

  /** Makes sure the rows from start to end are loaded or on their way. */
  want(start: number, end: number): void {
    const from = Math.floor(Math.max(start, 0) / this.pageSize);
    const to = Math.floor(Math.max(end, 0) / this.pageSize);
    for (let page = from; page <= to; page++) {
      if (page === 0 || page * this.pageSize < this.total) void this.fetch(page, from, to);
    }
  }

  close(): void {
    this.closed = true;
  }

  private async fetch(page: number, from: number, to: number): Promise<void> {
    if (this.pages.has(page) || this.loading.has(page)) return;
    this.loading.add(page);
    try {
      const result = await this.load(page * this.pageSize, this.pageSize);
      this.first ??= result;
      this.pages.set(page, result.rows);
      this.forgetFar(from, to);
      this.error = null;
    } catch (error) {
      this.error = error;
    } finally {
      this.loading.delete(page);
      if (!this.closed) this.changed();
    }
  }

  private forgetFar(from: number, to: number): void {
    if (this.pages.size <= this.keep) return;
    const middle = (from + to) / 2;
    const farthest = [...this.pages.keys()].sort((a, b) => Math.abs(b - middle) - Math.abs(a - middle));
    for (const page of farthest.slice(0, this.pages.size - this.keep)) this.pages.delete(page);
  }
}
