import { Link } from 'react-router-dom';
import { Brand, ThemeToggle } from '../components/Layout';

export function NotFoundPage() {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-6 px-4 text-center">
      <div className="flex w-full max-w-5xl items-center justify-between">
        <Brand />
        <ThemeToggle />
      </div>
      <div className="flex flex-col items-center gap-3">
        <p className="text-6xl font-bold text-brand-600 dark:text-brand-400">404</p>
        <h1 className="text-2xl font-bold">This timeline does not exist</h1>
        <p className="max-w-md text-sm text-slate-500 dark:text-slate-400">
          The page you are looking for may have been deleted, archived, or branched into another reality.
        </p>
        <Link
          to="/"
          className="mt-2 rounded-lg bg-brand-600 px-4 py-2 text-sm font-medium text-white hover:bg-brand-700"
        >
          Return to dashboard
        </Link>
      </div>
    </div>
  );
}
