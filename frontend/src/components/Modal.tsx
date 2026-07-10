'use client';

import React from "react";

interface ModalProps {
  isOpen: boolean;
  onClose: () => void;
  title: string;
  children: React.ReactNode;
  style?: React.CSSProperties;
}

export default function Modal({ isOpen, onClose, title, children, style }: ModalProps) {
  if (!isOpen) return null;

  return (
    <div className="modal-overlay" onClick={onClose}>
      <div 
        className="modal-container" 
        style={style} 
        onClick={(e) => e.stopPropagation()}
      >
        <div className="modal-header">
          <h3 className="modal-title">{title}</h3>
          <button onClick={onClose} className="btn btn-secondary btn-sm">
            Close
          </button>
        </div>
        <div className="modal-body" style={{ marginTop: "16px" }}>
          {children}
        </div>
      </div>
    </div>
  );
}
