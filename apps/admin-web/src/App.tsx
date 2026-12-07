export default function App() {
  return (
    <main className="flex min-h-screen items-center justify-center bg-slate-950 px-6 text-slate-100">
      <section className="w-full max-w-xl rounded-2xl border border-slate-800 bg-slate-900/80 p-8 shadow-2xl">
        <p className="text-sm font-medium uppercase tracking-[0.3em] text-cyan-400">Anducore DMC</p>
        <h1 className="mt-4 text-3xl font-semibold">Console administrativo</h1>
        <p className="mt-4 leading-7 text-slate-300">
          Base inicial da interface web do Device Management Center. O fluxo de primeiro acesso,
          autenticação e administração será implementado na próxima etapa.
        </p>
      </section>
    </main>
  );
}
