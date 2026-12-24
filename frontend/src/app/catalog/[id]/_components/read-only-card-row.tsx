export type ReadOnlyCardRowProps = {
  card: { id: string; front: string; back: string };
};

export function ReadOnlyCardRow({ card }: ReadOnlyCardRowProps) {
  return (
    <div
      className="rounded-lg border border-border bg-background px-4 py-3"
      data-testid={`read-only-card-${card.id}`}
    >
      <p className="truncate text-sm font-medium">{card.front}</p>
      <p className="truncate text-sm text-muted-foreground">{card.back}</p>
    </div>
  );
}
