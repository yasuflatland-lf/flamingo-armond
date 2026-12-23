"use client";

import { useMutation } from "@apollo/client/react";
import type { JSX } from "react";
import {
  BatchImportWizard,
  type ImportResult,
} from "@/components/batch-import/batch-import-wizard";
import { AdminMasterCardsConnectionDocument } from "@/generated/graphql";
import { AdminImportMasterCards } from "./queries";

export function MasterBatchImportForm(props: {
  masterId: string;
  deckName: string;
  onImported?: () => void;
  onCancel?: () => void;
}): JSX.Element {
  const { masterId, deckName, onImported, onCancel } = props;
  const [runImport, { loading: importing }] = useMutation(AdminImportMasterCards);

  async function onImport(payload: string): Promise<ImportResult | null> {
    const result = await runImport({
      variables: { input: { masterCardgroupId: masterId, payload } },
    });
    return result.data?.adminImportMasterCards ?? null;
  }

  return (
    <BatchImportWizard
      onImport={onImport}
      importing={importing}
      refetchDocument={AdminMasterCardsConnectionDocument}
      target="MASTER_CARDGROUP"
      targetId={masterId}
      targetName={deckName}
      onImported={onImported}
      onCancel={onCancel}
    />
  );
}
