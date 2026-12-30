import React, { ReactElement } from "react";
import Button from "../Button/Button";
import Checkbox from "../Checkbox";
import Input from "../Input/Input";
import Modal from "../Modal/Modal";
import Name from "../Name/Name";
import styles from "./InstanceActionConfirmationModal.module.scss";

type Props = {
  isVisible: boolean;
  actionName: string;
  description: string;
  // only for shutdown actions: a collapsed disclosure lets operators opt
  // into a custom timeout (Ganeti's default of 120s is used otherwise)
  showTimeoutOption: boolean;
  timeoutValue: string;
  onTimeoutValueChange: (value: string) => void;
  sendTimeout: boolean;
  onSendTimeoutChange: (send: boolean) => void;
  instanceName: string;
  onConfirm: () => void;
  onHide: () => void;
};

function InstanceActionConfirmationModal({
  isVisible,
  actionName,
  description,
  showTimeoutOption,
  timeoutValue,
  onTimeoutValueChange,
  sendTimeout,
  onSendTimeoutChange,
  instanceName,
  onConfirm,
  onHide,
}: Props): ReactElement {
  return (
    <Modal hideModal={onHide} isVisible={isVisible}>
      <p>Are you sure you would like to {actionName}</p>
      <Name>{instanceName}</Name>

      {description && <p className={styles.description}>{description}</p>}

      {showTimeoutOption && (
        <details className={styles.timeoutDetails}>
          <summary>Adjust shutdown timeout</summary>

          <label className={styles.timeoutToggle}>
            <Checkbox
              checked={sendTimeout}
              onChange={() => onSendTimeoutChange(!sendTimeout)}
            />
            <span>
              Use a custom timeout instead of Ganeti&apos;s default (120
              seconds)
            </span>
          </label>

          {sendTimeout && (
            <Input
              type="text"
              label="Timeout in seconds"
              name="timeout"
              value={timeoutValue}
              onChange={(event) => onTimeoutValueChange(event.target.value)}
            />
          )}
        </details>
      )}

      <div className={styles.buttons}>
        <Button
          onClick={() => {
            onConfirm();
            onHide();
          }}
          label={actionName}
          danger
          primary
        />
        <Button onClick={onHide} label="Cancel" />
      </div>
    </Modal>
  );
}

export default InstanceActionConfirmationModal;
