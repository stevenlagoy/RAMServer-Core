import background from "@assets/background.png";
import gopher from "@assets/gopher.png";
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
                <h1>Go Fish</h1>
                <p className={styles.intro}>Play Go Fish on RAMServer</p>
                <ConnectForm connecting={connecting} onConnect={onConnect} />
                {error && <p className={styles.error} role="alert">{error}</p>}
            </section>
        </main>
    );
}