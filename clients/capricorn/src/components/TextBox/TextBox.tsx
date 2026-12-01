import styles from "./TextBox.module.scss";

type Props = {
    id: string,
    text: string,
}

export default function TextBox({id, text}: Props) {
    return (
        <div className={styles.textBox} id={id}>
            <p>{text}</p>
        </div>
    )
}