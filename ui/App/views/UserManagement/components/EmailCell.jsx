import React, {useState} from "react";
import {faPencilAlt} from "@fortawesome/free-solid-svg-icons";
import {FontAwesomeIcon} from "@fortawesome/react-fontawesome";
import {useTranslation} from "react-i18next";
import userApi from "../../../../api/resources/user";
import Button from "../../../components/Button";

const EmailCell = ({user, onSaved}) => {
    const {t} = useTranslation();
    const [email, setEmail] = useState(null);

    const save = async (e) => {
        e.preventDefault();
        try {
            await userApi.changeEmail(user.username, email);
        } catch {
            return; // the api client shows the error
        }
        setEmail(null);
        onSaved();
    };

    if (email === null) {
        return (
            <>
                {user.email || "—"}
                <button type="button" className="ml-2 hover:text-orange" title={t("users.edit_email")}
                        aria-label={t("users.edit_email")} onClick={() => setEmail(user.email || "")}>
                    <FontAwesomeIcon icon={faPencilAlt}/>
                </button>
            </>
        );
    }

    return (
        <form onSubmit={save} className="flex items-center py-1">
            <input className="shadow appearance-none border w-full py-1 px-2 mr-2 text-black" type="email" autoFocus
                   aria-label={t("email")} value={email} onChange={e => setEmail(e.target.value)}/>
            <Button isSubmit={true} type="success" size="sm" className="mr-2">{t("save")}</Button>
            <Button size="sm" onClick={() => setEmail(null)}>{t("cancel")}</Button>
        </form>
    );
};

export default EmailCell;
