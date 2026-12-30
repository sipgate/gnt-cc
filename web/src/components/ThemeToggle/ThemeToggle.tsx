import {
  faCircleHalfStroke,
  faMoon,
  faSun,
} from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import classNames from "classnames";
import React, { ReactElement, useContext } from "react";
import ThemeContext from "../../contexts/ThemeContext";
import { Theme } from "../../contexts/ThemeContext";
import Dropdown, { Alignment } from "../Dropdown/Dropdown";
import styles from "./ThemeToggle.module.scss";

const OPTIONS: { theme: Theme; icon: typeof faSun; label: string }[] = [
  { theme: "light", icon: faSun, label: "Light" },
  { theme: "system", icon: faCircleHalfStroke, label: "System" },
  { theme: "dark", icon: faMoon, label: "Dark" },
];

export const ThemeToggle = (): ReactElement => {
  const { theme, setTheme } = useContext(ThemeContext);

  const current = OPTIONS.find(({ theme: option }) => option === theme);

  return (
    <Dropdown align={Alignment.RIGHT} icon={current?.icon}>
      {OPTIONS.map(({ theme: option, icon, label }) => (
        <div
          key={option}
          className={classNames(styles.option, {
            [styles.selected]: option === theme,
          })}
          onClick={() => setTheme(option)}
        >
          <FontAwesomeIcon icon={icon} />
          <span>{label}</span>
        </div>
      ))}
    </Dropdown>
  );
};

export default ThemeToggle;
