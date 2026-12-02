import { useState, type ReactNode } from "react";

/**
 * The relief rule: categorical slots 2 and 3 sit below 3:1 on the light surface,
 * so every chart must offer a table view of the same numbers.
 */
export function TableToggle({ children, table }: { children: ReactNode; table: ReactNode }) {
  const [asTable, setAsTable] = useState(false);
  return (
    <>
      <div className="toolbar">
        <div />
        <button className="link" onClick={() => setAsTable((v) => !v)}>
          {asTable ? "Show chart" : "Show table"}
        </button>
      </div>
      {asTable ? table : children}
    </>
  );
}
