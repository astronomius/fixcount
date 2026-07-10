'use client';

import React, { useState } from "react";
import { AccountNode } from "@/lib/types";

interface AccountTreeProps {
  tree: AccountNode[];
  onDeleteAccount: (id: string) => void;
}

export default function AccountTree({ tree, onDeleteAccount }: AccountTreeProps) {
  const [collapsedMap, setCollapsedMap] = useState<{ [id: string]: boolean }>({});

  const toggleCollapse = (id: string) => {
    setCollapsedMap((prev) => ({
      ...prev,
      [id]: !prev[id],
    }));
  };

  const renderTreeNode = (node: AccountNode, depth: number = 0) => {
    const isCollapsed = collapsedMap[node.id];
    const hasChildren = node.children && node.children.length > 0;

    return (
      <div key={node.id} className="tree-node-container" style={{ margin: "2px 0" }}>
        <div className="tree-node" style={{ paddingLeft: `${depth * 16}px` }}>
          <div style={{ display: "flex", alignItems: "center", gap: "6px" }}>
            {hasChildren ? (
              <span className="tree-toggle" style={{ cursor: "pointer" }} onClick={() => toggleCollapse(node.id)}>
                {isCollapsed ? "▶" : "▼"}
              </span>
            ) : (
              <span style={{ width: "18px", display: "inline-block" }}></span>
            )}
            <span style={{ fontFamily: "monospace", color: "hsl(var(--text-muted))" }}>
              [{node.code}]
            </span>
            <span style={{ fontWeight: 500 }}>{node.name}</span>
            <span 
              className={`badge-${node.type.toLowerCase().replace("account_type_", "")}`} 
              style={{ 
                fontSize: "10px", 
                padding: "2px 6px", 
                borderRadius: "4px", 
                backgroundColor: "rgba(255,255,255,0.05)", 
                marginLeft: "8px" 
              }}
            >
              {node.type.replace("ACCOUNT_TYPE_", "")}
            </span>
          </div>

          <button 
            onClick={() => onDeleteAccount(node.id)} 
            className="btn btn-danger btn-sm" 
            style={{ padding: "2px 6px", fontSize: "10px" }}
          >
            Delete
          </button>
        </div>

        {hasChildren && !isCollapsed && (
          <div className="tree-node-wrapper">
            {node.children.map((child) => renderTreeNode(child, depth + 1))}
          </div>
        )}
      </div>
    );
  };

  return (
    <div className="report-card">
      {tree.map((root) => renderTreeNode(root, 0))}
    </div>
  );
}
