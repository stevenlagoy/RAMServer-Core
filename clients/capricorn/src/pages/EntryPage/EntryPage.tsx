import background from "@assets/background.png";
import capricorn from "@assets/capricorn.png";
import packageJson from "../../../package.json";
import ConnectForm from "../../components/ConnectForm";
import styles from "./EntryPage.module.scss";

type Props = {
    connecting: boolean;
    error: string;
    onConnect: (displayName: string, address: string) => void;
};

export default function EntryPage({ connecting, error, onConnect }: Props) {
    return (
        <main className={styles.page} style={{ backgroundImage: `url(${background})` }}>
            <section className={styles.entry}>
                <img className={styles.emblem} src={capricorn} alt="" draggable={false} />
                <h1>Capricorn</h1>
                <p className={styles.intro}>Connect to RAMServer to choose a game.</p>
                <ConnectForm connecting={connecting} onConnect={onConnect} />
                {error && <p className={styles.error} role="alert">{error}</p>}
            </section>
            <small className={styles.version}>Client v{packageJson.version}</small>
        </main>
    );
}
